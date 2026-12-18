package specs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// RemoteCacheDir computes the deterministic shared bare cache path inside git-common-dir.
func RemoteCacheDir(gitCommonDir, remoteURL string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(remoteURL)))
	key := hex.EncodeToString(h[:8])
	return filepath.Join(gitCommonDir, "syspec", "cache", key+".git")
}

// RemoteCacheLockPath returns the shared lock path protecting the bare cache across worktrees.
func RemoteCacheLockPath(gitCommonDir string) string {
	return filepath.Join(gitCommonDir, "syspec", "cache.lock")
}

// EnsureRemoteCache initializes (or reuses) the shared bare cache in git-common-dir
// and fetches the remote so pinnedRef can be resolved.
func EnsureRemoteCache(
	ctx context.Context,
	runner *gitx.Runner,
	gitCommonDir string,
	remoteURL string,
	pinnedRef string,
	forceUnlock bool,
) (cacheDir string, resolvedCommit string, warnings []errs.Warning, err error) {
	if err := security.ValidateRemoteURL(remoteURL); err != nil {
		return "", "", nil, err
	}
	if pinnedRef == "" {
		pinnedRef = "HEAD"
	} else if err := security.ValidateRefArg("--ref", pinnedRef); err != nil {
		return "", "", nil, err
	}

	fl, err := lock.Acquire(RemoteCacheLockPath(gitCommonDir), "remote-cache", forceUnlock, lock.DefaultTTL)
	if err != nil {
		return "", "", nil, err
	}
	defer fl.Release()
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale shared remote cache lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cacheDir = RemoteCacheDir(gitCommonDir, remoteURL)
	if err := initOrConfigureBareCache(ctx, runner, cacheDir, remoteURL); err != nil {
		return "", "", warnings, err
	}

	if err := fetchBareCache(ctx, runner, cacheDir, remoteURL); err != nil {
		return "", "", warnings, err
	}

	resolvedCommit, err = ResolveRemoteRef(ctx, runner, cacheDir, pinnedRef)
	if err != nil {
		return "", "", warnings, err
	}
	return cacheDir, resolvedCommit, warnings, nil
}

func initOrConfigureBareCache(ctx context.Context, runner *gitx.Runner, cacheDir, remoteURL string) error {
	if _, err := os.Stat(filepath.Join(cacheDir, "HEAD")); os.IsNotExist(err) {
		if err := os.MkdirAll(cacheDir, 0755); err != nil {
			return errs.Wrap(errs.ErrInternal, "cannot create bare cache directory", err)
		}
		if res, err := runner.Run(ctx, gitx.RunOptions{}, "init", "--bare", cacheDir); err != nil {
			return errs.Wrap(errs.ErrGitCommandFailed, "failed initializing bare cache: "+res.StderrStr(), err)
		}
		if res, err := runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "remote", "add", "origin", remoteURL); err != nil {
			return errs.Wrap(errs.ErrGitCommandFailed, "failed adding origin to bare cache: "+res.StderrStr(), err)
		}
	} else {
		// Ensure origin URL matches (handles URL changes cleanly)
		_, _ = runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "remote", "set-url", "origin", remoteURL)
	}
	// Ensure standard fetch refspec maps remote branches cleanly
	_, _ = runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	return nil
}

func fetchBareCache(ctx context.Context, runner *gitx.Runner, cacheDir, remoteURL string) error {
	res, err := runner.Run(ctx, gitx.RunOptions{
		GitDir:  cacheDir,
		Network: true,
	}, "fetch", "--prune", "--tags", "--force", "origin")
	if err != nil {
		stderr := res.StderrStr()
		if gitx.ClassifyAuthError(stderr) {
			return errs.Wrap(errs.ErrAuthRequired, "authentication failed fetching remote specs repository ("+security.MaskURL(remoteURL)+"): "+stderr, err)
		}
		return errs.Wrap(errs.ErrGitCommandFailed, "failed fetching remote specs repository ("+security.MaskURL(remoteURL)+"): "+stderr, err)
	}
	return nil
}

// ResolveRemoteRef dereferences pinnedRef (branch, lightweight/annotated tag, or commit)
// to its underlying commit SHA inside the bare cache.
func ResolveRemoteRef(ctx context.Context, runner *gitx.Runner, cacheDir, pinnedRef string) (string, error) {
	opts := gitx.RunOptions{GitDir: cacheDir}
	candidates := []string{
		"refs/tags/" + pinnedRef,
		"refs/remotes/origin/" + pinnedRef,
		"refs/heads/" + pinnedRef,
		pinnedRef,
	}
	if pinnedRef == "HEAD" {
		if defBranch := DetectRemoteDefaultBranch(ctx, runner, cacheDir); defBranch != "" {
			if sha, err := runner.ResolveCommit(ctx, opts, "refs/remotes/origin/"+defBranch); err == nil && sha != "" {
				return sha, nil
			}
		}
		candidates = []string{
			"refs/remotes/origin/HEAD",
			"refs/remotes/origin/main",
			"refs/remotes/origin/master",
			"HEAD",
		}
	}
	for _, cand := range candidates {
		if sha, err := runner.ResolveCommit(ctx, opts, cand); err == nil && sha != "" {
			return sha, nil
		}
	}
	return "", errs.New(errs.ErrSpecNotFound, "cannot resolve pinnedRef in remote specs repository: "+pinnedRef)
}

// DetectRemoteDefaultBranch discovers the default branch name of origin in cacheDir
// (via symbolic-ref, ls-remote --symref HEAD, or main/master fallback) so `init <url>`
// works without requiring `--ref`.
func DetectRemoteDefaultBranch(ctx context.Context, runner *gitx.Runner, cacheDir string) string {
	opts := gitx.RunOptions{GitDir: cacheDir}
	if res, err := runner.Run(ctx, opts, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		ref := strings.TrimSpace(res.StdoutStr())
		if strings.HasPrefix(ref, "refs/remotes/origin/") {
			return strings.TrimPrefix(ref, "refs/remotes/origin/")
		}
	}
	if res, err := runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir, Network: true}, "ls-remote", "--symref", "origin", "HEAD"); err == nil {
		for _, line := range strings.Split(res.StdoutStr(), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "ref: refs/heads/") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				branch := strings.TrimPrefix(fields[1], "refs/heads/")
				if branch != "" {
					return branch
				}
			}
		}
	}
	for _, cand := range []string{"main", "master"} {
		if sha, err := runner.ResolveCommit(ctx, opts, "refs/remotes/origin/"+cand); err == nil && sha != "" {
			return cand
		}
	}
	if res, err := runner.Run(ctx, opts, "for-each-ref", "--format=%(refname:short)", "refs/remotes/origin/"); err == nil {
		var branches []string
		for _, line := range strings.Split(strings.TrimSpace(res.StdoutStr()), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line == "origin/HEAD" {
				continue
			}
			branches = append(branches, strings.TrimPrefix(line, "origin/"))
		}
		if len(branches) == 1 {
			return branches[0]
		}
	}
	return "main"
}

// IndexRemote reads and hashes specifications directly from the bare Git object DB
// at cfg.Specs.ResolvedCommit without checking out any working tree (immune to core.autocrlf).
// When doFetch is true, fetches upstream first to compute updateAvailable, upstreamLatest, and REF_DIVERGED.
func IndexRemote(
	ctx context.Context,
	runner *gitx.Runner,
	gitCommonDir string,
	cfg *config.Config,
	doFetch bool,
	forceUnlock bool,
) (*IndexResult, error) {
	if err := security.ValidateRemoteURL(cfg.Specs.URL); err != nil {
		return nil, err
	}

	cacheDir := RemoteCacheDir(gitCommonDir, cfg.Specs.URL)
	result := &IndexResult{
		ResolvedCommit: cfg.Specs.ResolvedCommit,
		SpecsRepoDir:   cacheDir,
		CaseMismatches: make(map[string]string),
	}

	// Acquire shared cache lock when initializing or fetching
	needInit := false
	if _, err := os.Stat(filepath.Join(cacheDir, "HEAD")); os.IsNotExist(err) {
		needInit = true
	}

	if needInit || doFetch {
		fl, err := lock.Acquire(RemoteCacheLockPath(gitCommonDir), "remote-fetch", forceUnlock, lock.DefaultTTL)
		if err != nil {
			return nil, err
		}
		defer fl.Release()
		if fl.Recovered {
			result.Warnings = append(result.Warnings, errs.Warning{
				Code:    errs.WarnStaleLockRecovered,
				Message: "recovered stale shared remote cache lock",
				Details: map[string]any{"lockPath": fl.Path},
			})
		}

		if err := initOrConfigureBareCache(ctx, runner, cacheDir, cfg.Specs.URL); err != nil {
			return nil, err
		}
		if err := fetchBareCache(ctx, runner, cacheDir, cfg.Specs.URL); err != nil {
			return nil, err
		}
	}

	// Verify resolvedCommit exists locally in bare cache; if missing and not fetched yet, fetch once.
	commitToRead := cfg.Specs.ResolvedCommit
	if commitToRead == "" {
		var err error
		commitToRead, err = ResolveRemoteRef(ctx, runner, cacheDir, cfg.Specs.PinnedRef)
		if err != nil {
			return nil, err
		}
		result.ResolvedCommit = commitToRead
	} else {
		if _, err := runner.ResolveCommit(ctx, gitx.RunOptions{GitDir: cacheDir}, commitToRead); err != nil {
			if !doFetch {
				if fErr := fetchBareCache(ctx, runner, cacheDir, cfg.Specs.URL); fErr != nil {
					return nil, fErr
				}
			}
			if _, err2 := runner.ResolveCommit(ctx, gitx.RunOptions{GitDir: cacheDir}, commitToRead); err2 != nil {
				return nil, errs.Wrap(errs.ErrSpecsRepoNotFound, "resolvedCommit "+commitToRead+" not found in remote specs cache", err2)
			}
		}
	}

	// If fetched, compare upstream latest against resolvedCommit without mutating resolvedCommit.
	if doFetch && cfg.Specs.PinnedRef != "" {
		upstreamSHA, err := ResolveRemoteRef(ctx, runner, cacheDir, cfg.Specs.PinnedRef)
		if err == nil && upstreamSHA != "" {
			result.UpstreamLatest = upstreamSHA
			if upstreamSHA != commitToRead {
				result.UpdateAvailable = true
				isAnc, ancErr := runner.IsAncestor(ctx, gitx.RunOptions{GitDir: cacheDir}, commitToRead, upstreamSHA)
				if ancErr == nil && !isAnc {
					result.RefDiverged = true
				}
			}
		}
	}

	// Read tree directly from Git object DB
	treeEntries, err := runner.ListTree(ctx, cacheDir, commitToRead)
	if err != nil {
		return nil, err
	}

	// Filter relevant blobs before streaming cat-file --batch
	filters := cfg.Specs.Filters.Normalized()
	var toRead []gitx.TreeEntry
	submoduleWarned := false

	for _, te := range treeEntries {
		if te.IsSubmodule() {
			if pathInSpecPerimeter(te.Path, cfg.Specs.SpecRoots) && !submoduleWarned {
				submoduleWarned = true
				result.Warnings = append(result.Warnings, errs.Warning{
					Code:    errs.WarnSubmodulePresent,
					Message: "submodule detected inside specs perimeter; skipped without traversing",
					Details: map[string]any{"path": te.Path},
				})
			}
			continue
		}
		if te.IsSymlink() {
			if filters.SymlinkPolicy != canon.SymlinkPolicyHashTarget {
				continue
			}
		} else if !te.IsBlob() {
			continue
		}
		if !pathInSpecPerimeter(te.Path, cfg.Specs.SpecRoots) {
			continue
		}
		toRead = append(toRead, te)
	}

	var hashedEntries []rawFileEntry
	if len(toRead) > 0 {
		batch, err := runner.OpenBatchObjectReader(ctx, cacheDir)
		if err != nil {
			return nil, err
		}
		defer batch.Close()

		for _, te := range toRead {
			var hr canon.HashResult
			var headBuf bytes.Buffer
			readErr := batch.ReadObject(te.OID, func(objType string, size int64, r io.Reader) error {
				var hErr error
				hr, hErr = canon.HashStream(io.TeeReader(r, &limitedWriter{w: &headBuf, remaining: specHeaderPeekBytes}))
				return hErr
			})
			if readErr != nil {
				return nil, readErr
			}
			if hr.IsLFSPointer {
				result.Warnings = append(result.Warnings, errs.Warning{
					Code:    errs.WarnLFSPointerDetected,
					Message: "Git LFS pointer detected; hashed deterministically on pointer metadata",
					Details: map[string]any{"specPath": te.Path, "lfsOid": hr.LFSOID, "lfsSize": hr.LFSSize},
				})
			}
			var targetRepos []string
			if !hr.IsBinary && !hr.IsLFSPointer {
				targetRepos = ExtractTargetRepos(headBuf.String())
			}
			hashedEntries = append(hashedEntries, rawFileEntry{
				Path:        te.Path,
				HashResult:  hr,
				TargetRepos: targetRepos,
			})
		}
	}

	result.Specs = buildIndexedSpecs(hashedEntries, cfg.Specs.SpecRoots, filters)
	return result, nil
}

func pathInSpecPerimeter(p string, specRoots []string) bool {
	if len(specRoots) == 0 {
		return true
	}
	for _, rawRoot := range specRoots {
		clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rawRoot), "\\", "/"), "./")
		if clean == "" || clean == "." {
			return true
		}
		if security.IsGlobPattern(clean) {
			if canon.MatchGlob(clean, p) {
				return true
			}
			continue
		}
		trimmed := strings.TrimSuffix(clean, "/")
		if p == trimmed || strings.HasPrefix(p, trimmed+"/") {
			return true
		}
	}
	return false
}
