package gitx

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// ResolveCommit resolves a ref or SHA to a full 40-char commit SHA, dereferencing
// annotated/lightweight tags via ^{commit} with fallback to direct commit verification.
func (r *Runner) ResolveCommit(ctx context.Context, opts RunOptions, ref string) (string, error) {
	res, err := r.Run(ctx, opts, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err == nil && res.StdoutStr() != "" {
		return res.StdoutStr(), nil
	}
	// Fallback: try direct ref verification
	res2, err2 := r.Run(ctx, opts, "rev-parse", "--verify", "--quiet", ref)
	if err2 == nil && res2.StdoutStr() != "" {
		return res2.StdoutStr(), nil
	}
	return "", errs.Wrap(errs.ErrGitCommandFailed, "cannot resolve commit ref "+ref, err)
}

// IsAncestor checks `git merge-base --is-ancestor <ancestor> <descendant>`.
func (r *Runner) IsAncestor(ctx context.Context, opts RunOptions, ancestor, descendant string) (bool, error) {
	res, err := r.Run(ctx, opts, "merge-base", "--is-ancestor", ancestor, descendant)
	if err == nil {
		return true, nil
	}
	if res.ExitCode == 1 {
		return false, nil
	}
	return false, errs.Wrap(errs.ErrGitCommandFailed, "merge-base check failed: "+res.StderrStr(), err)
}

// ResolveBaseBranchRef resolves an optional baseBranch name to an existing local or remote ref.
func (r *Runner) ResolveBaseBranchRef(ctx context.Context, repoDir, baseBranch string) (string, bool) {
	candidates := []string{
		"refs/heads/" + baseBranch,
		"refs/remotes/origin/" + baseBranch,
		baseBranch,
	}
	for _, c := range candidates {
		if sha, err := r.ResolveCommit(ctx, RunOptions{Dir: repoDir}, c); err == nil && sha != "" {
			return sha, true
		}
	}
	return "", false
}

// CommitTouchedFiles returns the sorted NFC POSIX file paths modified by commitSha.
// For merge commits (>1 parent), compares against the first parent (--first-parent).
func (r *Runner) CommitTouchedFiles(ctx context.Context, repoDir, commitSha string) ([]string, bool, error) {
	parRes, err := r.Run(ctx, RunOptions{Dir: repoDir}, "rev-list", "--parents", "-n", "1", commitSha)
	if err != nil {
		return nil, false, errs.Wrap(errs.ErrGitCommandFailed, "failed inspecting commit parents", err)
	}
	fields := strings.Fields(parRes.StdoutStr())
	isMerge := len(fields) > 2

	var args []string
	if isMerge {
		args = []string{"diff-tree", "--first-parent", "--no-commit-id", "--name-only", "-r", "-z", commitSha}
	} else {
		args = []string{"diff-tree", "--root", "--no-commit-id", "--name-only", "-r", "-z", commitSha}
	}
	res, err := r.Run(ctx, RunOptions{Dir: repoDir}, args...)
	if err != nil {
		return nil, isMerge, errs.Wrap(errs.ErrGitCommandFailed, "failed extracting touched files for commit "+commitSha, err)
	}

	seen := make(map[string]struct{})
	var files []string
	for _, tok := range bytes.Split(res.Stdout, []byte{0}) {
		if len(tok) == 0 {
			continue
		}
		p := norm.NFC.String(strings.ReplaceAll(string(tok), "\\", "/"))
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			files = append(files, p)
		}
	}
	sort.Strings(files)
	return files, isMerge, nil
}

// FilesModifiedAfterCommit returns all files touched in commits strictly after commitSha up to HEAD.
func (r *Runner) FilesModifiedAfterCommit(ctx context.Context, repoDir, commitSha string) (map[string]struct{}, error) {
	res, err := r.Run(ctx, RunOptions{Dir: repoDir}, "log", "--name-only", "--pretty=format:", "-z", commitSha+"..HEAD")
	if err != nil {
		return nil, err
	}
	modified := make(map[string]struct{})
	for _, tok := range bytes.Split(res.Stdout, []byte{0}) {
		s := strings.TrimSpace(string(tok))
		if s == "" {
			continue
		}
		p := norm.NFC.String(strings.ReplaceAll(s, "\\", "/"))
		modified[p] = struct{}{}
	}
	return modified, nil
}

// DetectRevertedCommit applies two heuristics over <commitSha>..HEAD:
// 1. Standard Git revert commit message reference ("This reverts commit <sha>")
// 2. Inverse patch-id match via `git patch-id --stable` (bounded to recent 100 commits).
// Returns (revertingCommitSha, method, reverted).
func (r *Runner) DetectRevertedCommit(ctx context.Context, repoDir, commitSha string) (string, string, bool) {
	// Heuristic 1: commit message metadata
	logRes, err := r.Run(ctx, RunOptions{Dir: repoDir}, "log", "--format=%H%x00%B%x1e", commitSha+"..HEAD")
	if err != nil || len(logRes.Stdout) == 0 {
		return "", "", false
	}

	shortSha := commitSha
	if len(shortSha) > 7 {
		shortSha = shortSha[:7]
	}

	records := bytes.Split(logRes.Stdout, []byte{0x1e})
	candidateCommits := make([]string, 0, len(records))
	for _, rec := range records {
		rec = bytes.TrimSpace(rec)
		if len(rec) == 0 {
			continue
		}
		sep := bytes.IndexByte(rec, 0)
		if sep <= 0 {
			continue
		}
		cSha := string(rec[:sep])
		body := string(rec[sep+1:])
		candidateCommits = append(candidateCommits, cSha)

		lowerBody := strings.ToLower(body)
		if strings.Contains(lowerBody, "this reverts commit "+strings.ToLower(commitSha)) ||
			strings.Contains(lowerBody, "this reverts commit "+strings.ToLower(shortSha)) {
			return cSha, "message", true
		}
	}

	// Heuristic 2: inverse patch-id comparison (bounded to avoid O(N) blowup on huge histories)
	origPatchID, ok := r.commitPatchID(ctx, repoDir, commitSha, false)
	if !ok || origPatchID == "" {
		return "", "", false
	}

	limit := len(candidateCommits)
	if limit > 100 {
		limit = 100
	}
	for i := 0; i < limit; i++ {
		cSha := candidateCommits[i]
		revID, ok := r.commitPatchID(ctx, repoDir, cSha, true)
		if ok && revID == origPatchID {
			return cSha, "patch-id", true
		}
	}
	return "", "", false
}

func (r *Runner) commitPatchID(ctx context.Context, repoDir, commitSha string, reverse bool) (string, bool) {
	args := []string{"diff-tree", "-p", "--no-commit-id"}
	if reverse {
		args = append(args, "-R")
	}
	args = append(args, commitSha)

	diffRes, err := r.Run(ctx, RunOptions{Dir: repoDir}, args...)
	if err != nil || len(bytes.TrimSpace(diffRes.Stdout)) == 0 {
		return "", false
	}
	pidRes, err := r.Run(ctx, RunOptions{Dir: repoDir, Stdin: diffRes.Stdout}, "patch-id", "--stable")
	if err != nil {
		return "", false
	}
	fields := strings.Fields(pidRes.StdoutStr())
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}
