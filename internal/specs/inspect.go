package specs

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/security"
)

const (
	// DefaultShowMaxBytes is the default 1 MiB ceiling for `git syspec show` and `diff` payloads.
	DefaultShowMaxBytes = 1024 * 1024
	// DefaultDiffHistoryWalk bounds fallback commit walks on legacy .syspec.json without specCommitSha.
	DefaultDiffHistoryWalk = 50
)

// ShowOptions configures `git syspec show`.
type ShowOptions struct {
	Spec        string
	File        string
	Ref         string
	MaxBytes    int64
	ForceUnlock bool
}

// ManifestEntry describes one file inside a `kind: "directory"` specification.
type ManifestEntry struct {
	RelPath  string `json:"relPath"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	IsBinary bool   `json:"isBinary"`
}

// ShowResult is the structured output of `git syspec show`.
type ShowResult struct {
	SpecPath       string          `json:"specPath"`
	File           string          `json:"file,omitempty"`
	Kind           string          `json:"kind"`
	SpecSHA256     string          `json:"specSha256"`
	ResolvedCommit string          `json:"resolvedCommit,omitempty"`
	Size           int64           `json:"size"`
	IsBinary       bool            `json:"isBinary"`
	Truncated      bool            `json:"truncated"`
	Content        string          `json:"content,omitempty"`
	Entries        []ManifestEntry `json:"entries,omitempty"`
	Warnings       []errs.Warning  `json:"-"`
}

// DiffOptions configures `git syspec diff`.
type DiffOptions struct {
	Spec        string
	Fetch       bool
	Context     int
	MaxBytes    int64
	ForceUnlock bool
}

// DiffResult is the structured output of `git syspec diff`.
type DiffResult struct {
	SpecPath         string         `json:"specPath"`
	Kind             string         `json:"kind"`
	Status           string         `json:"status"`
	BaseCommit       string         `json:"baseCommit,omitempty"`
	TargetCommit     string         `json:"targetCommit,omitempty"`
	BaseSpecSHA256   string         `json:"baseSpecSha256,omitempty"`
	TargetSpecSHA256 string         `json:"targetSpecSha256,omitempty"`
	HasChanges       bool           `json:"hasChanges"`
	IsBinary         bool           `json:"isBinary,omitempty"`
	Truncated        bool           `json:"truncated,omitempty"`
	UnifiedDiff      string         `json:"unifiedDiff,omitempty"`
	FilesChanged     []string       `json:"filesChanged,omitempty"`
	Warnings         []errs.Warning `json:"-"`
}

// ShowSpec reads the canonical content (for `kind: "file"`) or deterministic manifest
// (for `kind: "directory"`) zero-checkout in remote mode or directly from embedded mode.
func ShowSpec(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	opts ShowOptions,
) (*ShowResult, error) {
	if err := security.ValidateSpecArg(opts.Spec); err != nil {
		return nil, err
	}
	if opts.Ref != "" {
		if err := security.ValidateRefArg("--ref", opts.Ref); err != nil {
			return nil, err
		}
	}
	relFile := ""
	if strings.TrimSpace(opts.File) != "" {
		nf, fErr := security.NormalizeRelativeWithin(opts.File)
		if fErr != nil {
			return nil, fErr
		}
		relFile = nf
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultShowMaxBytes
	}

	var warnings []errs.Warning
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err := IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, false, opts.ForceUnlock)
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, idxRes.Warnings...)
		cand, err := resolveSpecCandidate(idxRes.Specs, opts.Spec)
		if err != nil {
			return nil, err
		}
		if relFile != "" && cand.Kind != config.SpecKindDir {
			return nil, errs.New(errs.ErrInvalidArgument, "--file can only be used with directory specifications")
		}

		commitToRead := idxRes.ResolvedCommit
		if opts.Ref != "" {
			resolved, rErr := ResolveRemoteRef(ctx, runner, idxRes.SpecsRepoDir, opts.Ref)
			if rErr != nil {
				return nil, rErr
			}
			commitToRead = resolved
		}
		return showFromGitObjectDB(ctx, runner, idxRes.SpecsRepoDir, commitToRead, cand, relFile, cfg.Specs.Filters.Normalized(), maxBytes, warnings)
	}

	// Embedded mode
	idxRes, err := IndexEmbedded(ctx, runner, codeCtx, cfg)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, idxRes.Warnings...)
	cand, err := resolveSpecCandidate(idxRes.Specs, opts.Spec)
	if err != nil {
		return nil, err
	}
	if relFile != "" && cand.Kind != config.SpecKindDir {
		return nil, errs.New(errs.ErrInvalidArgument, "--file can only be used with directory specifications")
	}

	if opts.Ref != "" {
		resolved, rErr := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: idxRes.SpecsRepoDir}, opts.Ref)
		if rErr != nil {
			return nil, rErr
		}
		specsGitDir := filepath.Join(idxRes.SpecsRepoDir, ".git")
		if gRes, gErr := runner.Run(ctx, gitx.RunOptions{Dir: idxRes.SpecsRepoDir}, "rev-parse", "--git-dir"); gErr == nil {
			gd := filepath.FromSlash(strings.TrimSpace(gRes.StdoutStr()))
			if !filepath.IsAbs(gd) {
				gd = filepath.Join(idxRes.SpecsRepoDir, gd)
			}
			specsGitDir = filepath.Clean(gd)
		}
		return showFromGitObjectDB(ctx, runner, specsGitDir, resolved, cand, relFile, cfg.Specs.Filters.Normalized(), maxBytes, warnings)
	}

	return showFromEmbeddedDisk(idxRes.SpecsRepoDir, idxRes.ResolvedCommit, cand, relFile, cfg.Specs.Filters.Normalized(), maxBytes, warnings)
}

func resolveSpecCandidate(indexed []IndexedSpec, query string) (config.SpecCandidate, error) {
	// Reject explicit path traversal early if query isn't a hex SHA prefix
	if !security.IsHexSHA(strings.TrimSpace(query)) {
		trimmed := strings.TrimSuffix(strings.TrimSpace(query), "/")
		if trimmed != "" {
			if _, err := security.NormalizeRelativeWithin(trimmed); err != nil {
				return config.SpecCandidate{}, err
			}
		}
	}
	candidates := make([]config.SpecCandidate, 0, len(indexed))
	for _, s := range indexed {
		candidates = append(candidates, s.ToCandidate())
	}
	return config.ResolveSpec(candidates, query, "")
}

func showFromGitObjectDB(
	ctx context.Context,
	runner *gitx.Runner,
	gitDir, commitSHA string,
	cand config.SpecCandidate,
	relFile string,
	filters canon.FilterRules,
	maxBytes int64,
	warnings []errs.Warning,
) (*ShowResult, error) {
	treeEntries, err := runner.ListTree(ctx, gitDir, commitSHA)
	if err != nil {
		return nil, err
	}

	if cand.Kind == config.SpecKindDir && relFile == "" {
		prefix := strings.TrimSuffix(cand.SpecPath, "/") + "/"
		var toRead []gitx.TreeEntry
		for _, te := range treeEntries {
			if !te.IsBlob() || !strings.HasPrefix(te.Path, prefix) {
				continue
			}
			rel := strings.TrimPrefix(te.Path, prefix)
			if !filters.Matches(rel) && !filters.Matches(te.Path) {
				continue
			}
			if !filters.Matches(te.Path) {
				continue
			}
			toRead = append(toRead, te)
		}

		var manifest []ManifestEntry
		var framed []canon.FramedFile
		var totalSize int64

		if len(toRead) > 0 {
			batch, bErr := runner.OpenBatchObjectReader(ctx, gitDir)
			if bErr != nil {
				return nil, bErr
			}
			defer batch.Close()

			for _, te := range toRead {
				var hr canon.HashResult
				rErr := batch.ReadObject(te.OID, func(_ string, _ int64, r io.Reader) error {
					var hErr error
					hr, hErr = canon.HashStream(r)
					return hErr
				})
				if rErr != nil {
					return nil, rErr
				}
				rel := strings.TrimPrefix(te.Path, prefix)
				manifest = append(manifest, ManifestEntry{
					RelPath:  rel,
					SHA256:   hr.SHA256,
					Size:     hr.Size,
					IsBinary: hr.IsBinary,
				})
				framed = append(framed, canon.FramedFile{RelPath: rel, FileSHA256: hr.SHA256})
				totalSize += hr.Size
			}
		}
		sort.Slice(manifest, func(i, j int) bool { return manifest[i].RelPath < manifest[j].RelPath })

		specSHA := ""
		if len(framed) > 0 {
			specSHA = canon.HashMultiFile(framed)
		}
		return &ShowResult{
			SpecPath:       cand.SpecPath,
			Kind:           config.SpecKindDir,
			SpecSHA256:     specSHA,
			ResolvedCommit: commitSHA,
			Size:           totalSize,
			Entries:        manifest,
			Warnings:       warnings,
		}, nil
	}

	// Single file spec (or explicit file inside a directory spec)
	targetPath := cand.SpecPath
	if cand.Kind == config.SpecKindDir && relFile != "" {
		targetPath = strings.TrimSuffix(cand.SpecPath, "/") + "/" + relFile
		if !filters.Matches(targetPath) {
			return nil, errs.New(errs.ErrSpecNotFound, "file "+relFile+" is excluded by filters in directory spec "+cand.SpecPath)
		}
	}
	var match *gitx.TreeEntry
	for i := range treeEntries {
		if treeEntries[i].Path == targetPath && treeEntries[i].IsBlob() {
			match = &treeEntries[i]
			break
		}
	}
	if match == nil {
		return nil, errs.New(errs.ErrSpecNotFound, "spec "+targetPath+" not found at commit "+commitSHA)
	}

	batch, bErr := runner.OpenBatchObjectReader(ctx, gitDir)
	if bErr != nil {
		return nil, bErr
	}
	defer batch.Close()

	var hr canon.HashResult
	var buf bytes.Buffer
	var truncated bool
	rErr := batch.ReadObject(match.OID, func(_ string, size int64, r io.Reader) error {
		if size > maxBytes {
			truncated = true
		}
		lr := io.TeeReader(r, &limitedWriter{w: &buf, remaining: maxBytes})
		var hErr error
		hr, hErr = canon.HashStream(lr)
		return hErr
	})
	if rErr != nil {
		return nil, rErr
	}

	res := &ShowResult{
		SpecPath:       cand.SpecPath,
		File:           relFile,
		Kind:           config.SpecKindFile,
		SpecSHA256:     hr.SHA256,
		ResolvedCommit: commitSHA,
		Size:           hr.Size,
		IsBinary:       hr.IsBinary,
		Truncated:      truncated || hr.Size > maxBytes,
		Warnings:       warnings,
	}
	if !hr.IsBinary && !res.Truncated {
		res.Content = normalizeDisplayText(buf.Bytes())
	}
	return res, nil
}

func showFromEmbeddedDisk(
	absSpecsDir, resolvedCommit string,
	cand config.SpecCandidate,
	relFile string,
	filters canon.FilterRules,
	maxBytes int64,
	warnings []errs.Warning,
) (*ShowResult, error) {
	if cand.Kind == config.SpecKindDir && relFile == "" {
		prefix := strings.TrimSuffix(cand.SpecPath, "/")
		dirAbs, err := security.JoinWithinRoot(absSpecsDir, prefix)
		if err != nil {
			return nil, err
		}
		var manifest []ManifestEntry
		var framed []canon.FramedFile
		var totalSize int64
		err = filepath.WalkDir(dirAbs, func(p string, d os.DirEntry, wErr error) error {
			if wErr != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			relOS, rErr := filepath.Rel(dirAbs, p)
			if rErr != nil {
				return nil
			}
			rel := norm.NFC.String(strings.ReplaceAll(relOS, "\\", "/"))
			fullRel := prefix + "/" + rel
			if !filters.Matches(rel) && !filters.Matches(fullRel) {
				return nil
			}
			if !filters.Matches(fullRel) {
				return nil
			}
			hr, hErr := canon.HashFile(p)
			if hErr != nil {
				return hErr
			}
			manifest = append(manifest, ManifestEntry{
				RelPath:  rel,
				SHA256:   hr.SHA256,
				Size:     hr.Size,
				IsBinary: hr.IsBinary,
			})
			framed = append(framed, canon.FramedFile{RelPath: rel, FileSHA256: hr.SHA256})
			totalSize += hr.Size
			return nil
		})
		if err != nil {
			return nil, errs.Wrap(errs.ErrInternal, "failed reading embedded spec directory", err)
		}
		sort.Slice(manifest, func(i, j int) bool { return manifest[i].RelPath < manifest[j].RelPath })
		specSHA := ""
		if len(framed) > 0 {
			specSHA = canon.HashMultiFile(framed)
		}
		return &ShowResult{
			SpecPath:       cand.SpecPath,
			Kind:           config.SpecKindDir,
			SpecSHA256:     specSHA,
			ResolvedCommit: resolvedCommit,
			Size:           totalSize,
			Entries:        manifest,
			Warnings:       warnings,
		}, nil
	}

	targetPath := cand.SpecPath
	if cand.Kind == config.SpecKindDir && relFile != "" {
		targetPath = strings.TrimSuffix(cand.SpecPath, "/") + "/" + relFile
		if !filters.Matches(targetPath) {
			return nil, errs.New(errs.ErrSpecNotFound, "file "+relFile+" is excluded by filters in directory spec "+cand.SpecPath)
		}
	}
	fileAbs, err := security.JoinWithinRoot(absSpecsDir, targetPath)
	if err != nil {
		return nil, err
	}
	if linfo, lErr := os.Lstat(fileAbs); lErr == nil && linfo.Mode()&os.ModeSymlink != 0 && filters.SymlinkPolicy != canon.SymlinkPolicyHashTarget {
		return nil, errs.New(errs.ErrSpecNotFound, "symlink excluded by symlinkPolicy: "+targetPath)
	}
	f, err := os.Open(fileAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errs.New(errs.ErrSpecNotFound, "spec not found on disk: "+targetPath)
		}
		return nil, errs.Wrap(errs.ErrInternal, "failed opening spec file", err)
	}
	defer f.Close()

	var buf bytes.Buffer
	hr, err := canon.HashStream(io.TeeReader(f, &limitedWriter{w: &buf, remaining: maxBytes}))
	if err != nil {
		return nil, errs.Wrap(errs.ErrInternal, "failed hashing spec file", err)
	}
	res := &ShowResult{
		SpecPath:       cand.SpecPath,
		File:           relFile,
		Kind:           config.SpecKindFile,
		SpecSHA256:     hr.SHA256,
		ResolvedCommit: resolvedCommit,
		Size:           hr.Size,
		IsBinary:       hr.IsBinary,
		Truncated:      hr.Size > maxBytes,
		Warnings:       warnings,
	}
	if !hr.IsBinary && !res.Truncated {
		res.Content = normalizeDisplayText(buf.Bytes())
	}
	return res, nil
}

// DiffSpec computes an actionable unified diff between the marked specification version
// and the current (or fetched upstream) specification version.
func DiffSpec(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	opts DiffOptions,
) (*DiffResult, error) {
	if err := security.ValidateSpecArg(opts.Spec); err != nil {
		return nil, err
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultShowMaxBytes
	}
	contextLines := opts.Context
	if contextLines <= 0 {
		contextLines = 3
	}

	var idxRes *IndexResult
	var err error
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, opts.Fetch, opts.ForceUnlock)
	} else {
		idxRes, err = IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}

	cand, err := resolveSpecCandidate(idxRes.Specs, opts.Spec)
	if err != nil {
		return nil, err
	}

	// Determine target commit & git run options
	var gitOpts gitx.RunOptions
	var gitDirForObjects string
	targetCommit := idxRes.ResolvedCommit
	if cfg.Specs.Mode == config.ModeRemote {
		gitOpts = gitx.RunOptions{GitDir: idxRes.SpecsRepoDir}
		gitDirForObjects = idxRes.SpecsRepoDir
		if opts.Fetch && idxRes.UpstreamLatest != "" {
			targetCommit = idxRes.UpstreamLatest
		}
	} else {
		gitOpts = gitx.RunOptions{Dir: idxRes.SpecsRepoDir}
		if gRes, gErr := runner.Run(ctx, gitx.RunOptions{Dir: idxRes.SpecsRepoDir}, "rev-parse", "--git-dir"); gErr == nil {
			gd := filepath.FromSlash(strings.TrimSpace(gRes.StdoutStr()))
			if !filepath.IsAbs(gd) {
				gd = filepath.Join(idxRes.SpecsRepoDir, gd)
			}
			gitDirForObjects = filepath.Clean(gd)
		}
	}

	targetSHA := cand.SpecSHA256
	if cfg.Specs.Mode == config.ModeRemote && opts.Fetch && targetCommit != idxRes.ResolvedCommit && targetCommit != "" {
		// Recompute target SHA at fetched upstream commit
		if shown, sErr := showFromGitObjectDB(ctx, runner, gitDirForObjects, targetCommit, cand, "", cfg.Specs.Filters.Normalized(), maxBytes, nil); sErr == nil {
			targetSHA = shown.SpecSHA256
		}
	}

	mapping := cfg.FindMappingByPath(cand.SpecPath)
	pathspec := strings.TrimSuffix(cand.SpecPath, "/")

	res := &DiffResult{
		SpecPath:         cand.SpecPath,
		Kind:             cand.Kind,
		TargetCommit:     targetCommit,
		TargetSpecSHA256: targetSHA,
		Warnings:         idxRes.Warnings,
	}

	// Unmapped (UNKNOWN) spec -> diff against empty tree
	if mapping == nil || mapping.CommitSHA == "" {
		res.Status = errs.StatusUnknown
		if targetCommit != "" {
			diffText, filesChanged, dErr := runner.DiffUnified(ctx, gitOpts, gitx.EmptyTreeSHA, targetCommit, pathspec, contextLines)
			if dErr != nil {
				return nil, dErr
			}
			applyDiffOutput(res, diffText, filesChanged, maxBytes)
		}
		res.HasChanges = true
		return res, nil
	}

	res.BaseSpecSHA256 = mapping.SpecSHA256
	if mapping.SpecSHA256 == targetSHA {
		res.Status = errs.StatusAligned
		res.BaseCommit = mapping.SpecCommitSHA
		if res.BaseCommit == "" {
			res.BaseCommit = targetCommit
		}
		res.HasChanges = false
		return res, nil
	}

	res.Status = errs.StatusSpecDrift

	// Primary O(1) path: use mapping.SpecCommitSHA if present and resolvable
	baseCommit := ""
	if mapping.SpecCommitSHA != "" {
		if resolved, rErr := runner.ResolveCommit(ctx, gitOpts, mapping.SpecCommitSHA); rErr == nil && resolved != "" {
			baseCommit = resolved
		}
	}

	// Fallback path for legacy .syspec.json without specCommitSha: bounded history walk
	if baseCommit == "" && targetCommit != "" && gitDirForObjects != "" {
		commits, lErr := runner.LogCommitsForPath(ctx, gitOpts, targetCommit, pathspec, DefaultDiffHistoryWalk)
		if lErr == nil {
			filters := cfg.Specs.Filters.Normalized()
			for _, c := range commits {
				shown, sErr := showFromGitObjectDB(ctx, runner, gitDirForObjects, c, cand, "", filters, 16, nil)
				if sErr == nil && shown.SpecSHA256 == mapping.SpecSHA256 {
					baseCommit = c
					break
				}
			}
		}
	}

	if baseCommit == "" {
		return nil, errs.New(
			errs.ErrDiffBaseUnavailable,
			"cannot locate historical specs commit matching marked specSha256 "+mapping.SpecSHA256[:12]+" for "+cand.SpecPath+"; inspect spec with 'git syspec show --spec "+cand.SpecPath+"'",
		).WithDetails(map[string]any{
			"specPath":       cand.SpecPath,
			"baseSpecSha256": mapping.SpecSHA256,
			"targetCommit":   targetCommit,
		})
	}

	res.BaseCommit = baseCommit
	diffText, filesChanged, dErr := runner.DiffUnified(ctx, gitOpts, baseCommit, targetCommit, pathspec, contextLines)
	if dErr != nil {
		return nil, dErr
	}
	applyDiffOutput(res, diffText, filesChanged, maxBytes)
	res.HasChanges = strings.TrimSpace(diffText) != "" || mapping.SpecSHA256 != targetSHA
	return res, nil
}

func applyDiffOutput(res *DiffResult, diffText string, filesChanged []string, maxBytes int64) {
	res.FilesChanged = filesChanged
	if strings.Contains(diffText, "Binary files ") && strings.Contains(diffText, " differ") {
		res.IsBinary = true
	}
	if int64(len(diffText)) > maxBytes {
		res.Truncated = true
		res.UnifiedDiff = diffText[:maxBytes] + "\n... [diff truncated]\n"
		return
	}
	res.UnifiedDiff = diffText
}

func normalizeDisplayText(raw []byte) string {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

type limitedWriter struct {
	w         *bytes.Buffer
	remaining int64
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	if lw.remaining > 0 {
		n := int64(len(p))
		if n > lw.remaining {
			n = lw.remaining
		}
		_, _ = lw.w.Write(p[:n])
		lw.remaining -= n
	}
	return len(p), nil
}
