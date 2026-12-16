package gitx

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// DirtyState reports granular working tree cleanliness.
type DirtyState struct {
	Dirty        bool `json:"dirty"`
	HasStaged    bool `json:"hasStaged"`
	HasUnstaged  bool `json:"hasUnstaged"`
	HasUntracked bool `json:"hasUntracked"`
}

// RepoContext captures resolved Git repository metadata and edge-case flags.
type RepoContext struct {
	TopLevel       string
	GitDir         string
	GitCommonDir   string
	UnbornHead     bool
	HeadSHA        string
	HeadBranch     string
	DetachedHead   bool
	IsShallow      bool
	SparseCheckout bool
	Submodules     []string
	Dirty          DirtyState
}

// ResolveRepoContext inspects the Git repository containing startDir.
// Distinguishes NOT_A_GIT_REPO from UNBORN_HEAD and detects detached HEAD,
// shallow clones, sparse-checkout (Git 2.20+ compatible), submodules, and dirty state.
func (r *Runner) ResolveRepoContext(ctx context.Context, startDir string) (*RepoContext, error) {
	if startDir == "" {
		var err error
		startDir, err = os.Getwd()
		if err != nil {
			return nil, errs.Wrap(errs.ErrInternal, "cannot determine working directory", err)
		}
	}
	absStart, err := filepath.Abs(startDir)
	if err != nil {
		return nil, errs.Wrap(errs.ErrInternal, "cannot resolve working directory", err)
	}

	topRes, err := r.Run(ctx, RunOptions{Dir: absStart}, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, errs.New(errs.ErrNotAGitRepo, "current directory is not inside a Git working tree")
	}
	topLevel := filepath.Clean(filepath.FromSlash(topRes.StdoutStr()))

	gitDirRes, err := r.Run(ctx, RunOptions{Dir: topLevel}, "rev-parse", "--git-dir")
	if err != nil {
		return nil, errs.Wrap(errs.ErrNotAGitRepo, "cannot resolve .git directory", err)
	}
	gitDir := resolveRelativePath(topLevel, gitDirRes.StdoutStr())

	commonRes, err := r.Run(ctx, RunOptions{Dir: topLevel}, "rev-parse", "--git-common-dir")
	var commonDir string
	if err == nil && commonRes.StdoutStr() != "" {
		commonDir = resolveRelativePath(topLevel, commonRes.StdoutStr())
	} else {
		commonDir = gitDir
	}

	rc := &RepoContext{
		TopLevel:     topLevel,
		GitDir:       gitDir,
		GitCommonDir: commonDir,
	}

	// Check HEAD (unborn vs valid commit)
	headRes, err := r.Run(ctx, RunOptions{Dir: topLevel}, "rev-parse", "--verify", "HEAD")
	if err != nil {
		rc.UnbornHead = true
	} else {
		rc.HeadSHA = headRes.StdoutStr()
		symRes, symErr := r.Run(ctx, RunOptions{Dir: topLevel}, "symbolic-ref", "-q", "--short", "HEAD")
		if symErr != nil {
			rc.DetachedHead = true
		} else {
			rc.HeadBranch = symRes.StdoutStr()
		}
	}

	// Detect shallow repository (Git 2.15+)
	shallowRes, err := r.Run(ctx, RunOptions{Dir: topLevel}, "rev-parse", "--is-shallow-repository")
	if err == nil && strings.EqualFold(shallowRes.StdoutStr(), "true") {
		rc.IsShallow = true
	}

	// Detect sparse-checkout (Git 2.20+ compatible via core.sparseCheckout config)
	sparseRes, err := r.Run(ctx, RunOptions{Dir: topLevel}, "config", "--bool", "--get", "core.sparseCheckout")
	if err == nil && strings.EqualFold(sparseRes.StdoutStr(), "true") {
		rc.SparseCheckout = true
	}

	// Detect gitlink submodules (mode 160000 in index)
	rc.Submodules = r.DetectSubmodules(ctx, topLevel)

	// Granular dirty state
	dirty, err := r.CheckDirty(ctx, topLevel)
	if err == nil {
		rc.Dirty = dirty
	}

	return rc, nil
}

func resolveRelativePath(base, raw string) string {
	p := filepath.FromSlash(strings.TrimSpace(raw))
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

// DetectSubmodules lists all submodule paths (mode 160000) recorded in the index.
func (r *Runner) DetectSubmodules(ctx context.Context, repoDir string) []string {
	res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "ls-files", "--stage", "-z")
	if err != nil || len(res.Stdout) == 0 {
		return nil
	}
	var subs []string
	entries := bytes.Split(res.Stdout, []byte{0})
	for _, entry := range entries {
		if len(entry) == 0 {
			continue
		}
		// Format: "<mode> <oid> <stage>\t<path>"
		tabIdx := bytes.IndexByte(entry, '\t')
		if tabIdx <= 0 {
			continue
		}
		meta := string(entry[:tabIdx])
		if strings.HasPrefix(meta, "160000 ") {
			p := norm.NFC.String(strings.ReplaceAll(string(entry[tabIdx+1:]), "\\", "/"))
			subs = append(subs, p)
		}
	}
	sort.Strings(subs)
	return subs
}

// CheckDirty parses `git status --porcelain=v1 -z` into granular dirty flags.
func (r *Runner) CheckDirty(ctx context.Context, repoDir string) (DirtyState, error) {
	res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "status", "--porcelain=v1", "-z")
	if err != nil {
		return DirtyState{}, err
	}
	var ds DirtyState
	tokens := bytes.Split(res.Stdout, []byte{0})
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if len(tok) < 3 {
			continue
		}
		x := tok[0]
		y := tok[1]
		if x == '?' && y == '?' {
			ds.HasUntracked = true
			ds.Dirty = true
			continue
		}
		if x == '!' && y == '!' {
			continue
		}
		if x != ' ' {
			ds.HasStaged = true
			ds.Dirty = true
		}
		if y != ' ' {
			ds.HasUnstaged = true
			ds.Dirty = true
		}
		// Rename/Copy records include an extra NUL-separated source path token.
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++
		}
	}
	return ds, nil
}

// PathExistsInTree checks whether posixPath exists in Git's tree at ref (e.g. HEAD).
// Useful to distinguish SPARSE_CHECKOUT_ACTIVE from missing/removed files.
func (r *Runner) PathExistsInTree(ctx context.Context, repoDir, ref, posixPath string) bool {
	if ref == "" || posixPath == "" {
		return false
	}
	res, err := r.RunWithPathspecs(ctx, RunOptions{Dir: repoDir}, []string{"ls-tree", "--name-only", ref}, []string{posixPath})
	return err == nil && strings.TrimSpace(string(res.Stdout)) != ""
}

// CheckWorktreeBusy detects in-progress merge, rebase, cherry-pick, revert, or bisect.
func CheckWorktreeBusy(gitDir string) (string, bool) {
	markers := []struct {
		name string
		op   string
	}{
		{"MERGE_HEAD", "merge"},
		{"REBASE_HEAD", "rebase"},
		{"rebase-merge", "rebase"},
		{"rebase-apply", "rebase"},
		{"CHERRY_PICK_HEAD", "cherry-pick"},
		{"REVERT_HEAD", "revert"},
		{"BISECT_LOG", "bisect"},
	}
	for _, m := range markers {
		if _, err := os.Stat(filepath.Join(gitDir, m.name)); err == nil {
			return m.op, true
		}
	}
	return "", false
}

// CheckBranchInUse checks `git worktree list --porcelain` to determine if branchName
// is already checked out in a worktree different from allowedWorktree (if non-empty).
func (r *Runner) CheckBranchInUse(ctx context.Context, repoDir, branchName, allowedWorktree string) (string, bool) {
	res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "worktree", "list", "--porcelain")
	if err != nil {
		return "", false
	}
	targetRef := "refs/heads/" + branchName
	allowedClean := ""
	if allowedWorktree != "" {
		if abs, err := filepath.Abs(allowedWorktree); err == nil {
			allowedClean = strings.ToLower(filepath.Clean(abs))
		}
	}

	var curWorktree string
	lines := strings.Split(string(res.Stdout), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			curWorktree = ""
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			curWorktree = filepath.Clean(filepath.FromSlash(strings.TrimPrefix(line, "worktree ")))
			continue
		}
		if strings.HasPrefix(line, "branch ") {
			b := strings.TrimPrefix(line, "branch ")
			if b == targetRef {
				if allowedClean != "" && strings.ToLower(curWorktree) == allowedClean {
					continue
				}
				return curWorktree, true
			}
		}
	}
	return "", false
}

// UserIdentity resolves the configured Git author identity (user.name, falling back to user.email).
func (r *Runner) UserIdentity(ctx context.Context, repoDir string) string {
	if res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "config", "--get", "user.name"); err == nil {
		if name := strings.TrimSpace(res.StdoutStr()); name != "" {
			return name
		}
	}
	if res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "config", "--get", "user.email"); err == nil {
		if email := strings.TrimSpace(res.StdoutStr()); email != "" {
			return email
		}
	}
	return ""
}

// DetectDefaultBranch attempts to detect the repository's default branch via origin/HEAD,
// falling back to the provided current branch name when available.
func (r *Runner) DetectDefaultBranch(ctx context.Context, repoDir, fallbackHeadBranch string) string {
	if res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil {
		b := strings.TrimSpace(res.StdoutStr())
		b = strings.TrimPrefix(b, "origin/")
		if b != "" {
			return b
		}
	}
	return strings.TrimSpace(fallbackHeadBranch)
}

// OriginURL returns the configured remote.origin.url for repoDir, or empty string if unset.
func (r *Runner) OriginURL(ctx context.Context, repoDir string) string {
	if res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "config", "--get", "remote.origin.url"); err == nil {
		return strings.TrimSpace(res.StdoutStr())
	}
	return ""
}

// CommitFile stages and creates an isolated commit exclusively for relPath (never bypassing Git hooks).
// Returns ("", false, nil) when relPath has no pending changes to commit.
func (r *Runner) CommitFile(ctx context.Context, repoDir, relPath, message string) (string, bool, error) {
	statusRes, err := r.RunWithPathspecs(ctx, RunOptions{Dir: repoDir}, []string{"status", "--porcelain=v1"}, []string{relPath})
	if err != nil {
		return "", false, errs.Wrap(errs.ErrGitCommandFailed, "failed inspecting status for "+relPath+": "+statusRes.StderrStr(), err)
	}
	if strings.TrimSpace(string(statusRes.Stdout)) == "" {
		return "", false, nil
	}

	if addRes, addErr := r.RunWithPathspecs(ctx, RunOptions{Dir: repoDir}, []string{"add"}, []string{relPath}); addErr != nil {
		return "", false, errs.Wrap(errs.ErrGitCommandFailed, "failed staging "+relPath+": "+addRes.StderrStr(), addErr)
	}

	commitRes, commitErr := r.RunWithPathspecs(ctx, RunOptions{Dir: repoDir}, []string{"commit", "-m", message}, []string{relPath})
	if commitErr != nil {
		lowErr := strings.ToLower(commitRes.StderrStr() + " " + commitRes.StdoutStr())
		if strings.Contains(lowErr, "hook") || strings.Contains(lowErr, "pre-commit") || strings.Contains(lowErr, "commit-msg") {
			return "", false, errs.Wrap(errs.ErrHookInterrupted, "git commit interrupted by local hook: "+strings.TrimSpace(commitRes.StderrStr()), commitErr)
		}
		return "", false, errs.Wrap(errs.ErrCommitFailed, "git commit failed for "+relPath+": "+strings.TrimSpace(commitRes.StderrStr()), commitErr)
	}

	headRes, headErr := r.Run(ctx, RunOptions{Dir: repoDir}, "rev-parse", "--verify", "HEAD")
	if headErr != nil {
		return "", true, nil
	}
	return strings.TrimSpace(headRes.StdoutStr()), true, nil
}

// IntersectsSubmodule checks whether targetPath is inside or equals any submodule path.
func IntersectsSubmodule(targetPath string, submodules []string) (string, bool) {
	if len(submodules) == 0 {
		return "", false
	}
	cleanTarget := strings.TrimSuffix(targetPath, "/")
	for _, sub := range submodules {
		cleanSub := strings.TrimSuffix(sub, "/")
		if cleanTarget == cleanSub ||
			strings.HasPrefix(cleanTarget, cleanSub+"/") ||
			strings.HasPrefix(cleanSub, cleanTarget+"/") {
			return cleanSub, true
		}
	}
	return "", false
}
