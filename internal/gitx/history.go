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
	args := []string{"diff-tree", "-p", "--no-prefix", "--no-commit-id"}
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

type recentCommitMsg struct {
	SHA       string
	LowerBody string
}

// HistoryCache amortizes Git history queries across all mapped specifications during a single
// `drift.Analyze` pass, eliminating redundant per-spec Git subprocess spawns while preserving
// identical deterministic reachability, modified-files, and revert-detection semantics.
type HistoryCache struct {
	runner        *Runner
	repoDir       string
	headSHA       string
	baseBranchSHA string

	headLoaded      bool
	recentMsgs      []recentCommitMsg
	recentHeadSet   map[string]bool
	revPatchLoaded  bool
	reversePatchIDs map[string][]string // inverse patch-id -> candidate commit SHAs (newest first)

	ancHeadCache  map[string]bool
	ancBaseCache  map[string]bool
	modFilesCache map[string]map[string]struct{}
	origPatchIDs  map[string]string
	origPatchSeen map[string]bool
	revertCache   map[string]revertCacheEntry
}

type revertCacheEntry struct {
	commit   string
	method   string
	reverted bool
}

// NewHistoryCache constructs a per-analysis Git history cache scoped to repoDir.
func (r *Runner) NewHistoryCache(repoDir, headSHA, baseBranchSHA string) *HistoryCache {
	return &HistoryCache{
		runner:        r,
		repoDir:       repoDir,
		headSHA:       strings.TrimSpace(headSHA),
		baseBranchSHA: strings.TrimSpace(baseBranchSHA),
		ancHeadCache:  make(map[string]bool),
		ancBaseCache:  make(map[string]bool),
		modFilesCache: make(map[string]map[string]struct{}),
		origPatchIDs:  make(map[string]string),
		origPatchSeen: make(map[string]bool),
		revertCache:   make(map[string]revertCacheEntry),
	}
}

func (hc *HistoryCache) ensureRecentHead(ctx context.Context) {
	if hc.headLoaded || hc.headSHA == "" {
		return
	}
	hc.headLoaded = true
	hc.recentHeadSet = make(map[string]bool)

	logRes, err := hc.runner.Run(ctx, RunOptions{Dir: hc.repoDir}, "log", "-n", "500", "--format=%H%x00%B%x1e", "HEAD")
	if err != nil || len(logRes.Stdout) == 0 {
		return
	}
	records := bytes.Split(logRes.Stdout, []byte{0x1e})
	hc.recentMsgs = make([]recentCommitMsg, 0, len(records))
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
		body := strings.ToLower(string(rec[sep+1:]))
		hc.recentHeadSet[cSha] = true
		hc.recentMsgs = append(hc.recentMsgs, recentCommitMsg{SHA: cSha, LowerBody: body})
	}
}

func (hc *HistoryCache) ensureReversePatchIDs(ctx context.Context) {
	if hc.revPatchLoaded || hc.headSHA == "" {
		return
	}
	hc.revPatchLoaded = true
	hc.reversePatchIDs = make(map[string][]string)

	// One streaming git log + one git patch-id computes inverse patch IDs for the most recent 100 non-merge commits.
	logRes, err := hc.runner.Run(ctx, RunOptions{Dir: hc.repoDir}, "log", "-n", "100", "-p", "-R", "--no-prefix", "--no-merges", "HEAD")
	if err != nil || len(bytes.TrimSpace(logRes.Stdout)) == 0 {
		return
	}
	pidRes, err := hc.runner.Run(ctx, RunOptions{Dir: hc.repoDir, Stdin: logRes.Stdout}, "patch-id", "--stable")
	if err != nil || len(pidRes.Stdout) == 0 {
		return
	}
	for _, line := range strings.Split(string(pidRes.Stdout), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, cSha := fields[0], fields[1]
		if pid != "" && cSha != "" {
			hc.reversePatchIDs[pid] = append(hc.reversePatchIDs[pid], cSha)
		}
	}
}

// IsAncestorOfHead returns whether commitSha is reachable from HEAD (memoized).
func (hc *HistoryCache) IsAncestorOfHead(ctx context.Context, commitSha string) bool {
	if hc.headSHA == "" || commitSha == "" {
		return false
	}
	if commitSha == hc.headSHA {
		return true
	}
	if v, ok := hc.ancHeadCache[commitSha]; ok {
		return v
	}
	hc.ensureRecentHead(ctx)
	if hc.recentHeadSet[commitSha] {
		hc.ancHeadCache[commitSha] = true
		return true
	}
	isAnc, err := hc.runner.IsAncestor(ctx, RunOptions{Dir: hc.repoDir}, commitSha, "HEAD")
	reachable := err == nil && isAnc
	hc.ancHeadCache[commitSha] = reachable
	return reachable
}

// IsAncestorOfBase returns whether commitSha is reachable from baseBranchSHA (memoized).
func (hc *HistoryCache) IsAncestorOfBase(ctx context.Context, commitSha string) (bool, bool) {
	if hc.baseBranchSHA == "" || commitSha == "" {
		return false, false
	}
	if commitSha == hc.baseBranchSHA {
		return true, true
	}
	if v, ok := hc.ancBaseCache[commitSha]; ok {
		return v, true
	}
	isAnc, err := hc.runner.IsAncestor(ctx, RunOptions{Dir: hc.repoDir}, commitSha, hc.baseBranchSHA)
	if err != nil {
		return false, false
	}
	hc.ancBaseCache[commitSha] = isAnc
	return isAnc, true
}

// FilesModifiedAfterCommit returns all files touched strictly after commitSha up to HEAD (memoized).
func (hc *HistoryCache) FilesModifiedAfterCommit(ctx context.Context, commitSha string) (map[string]struct{}, error) {
	if commitSha == "" || commitSha == hc.headSHA {
		return nil, nil
	}
	if cached, ok := hc.modFilesCache[commitSha]; ok {
		return cached, nil
	}
	mod, err := hc.runner.FilesModifiedAfterCommit(ctx, hc.repoDir, commitSha)
	if err != nil {
		return nil, err
	}
	hc.modFilesCache[commitSha] = mod
	return mod, nil
}

// DetectRevertedCommit checks whether commitSha was reverted in commitSha..HEAD using
// cached commit messages and batch-computed inverse patch IDs.
func (hc *HistoryCache) DetectRevertedCommit(ctx context.Context, commitSha string) (string, string, bool) {
	if commitSha == "" || commitSha == hc.headSHA {
		return "", "", false
	}
	if cached, ok := hc.revertCache[commitSha]; ok {
		return cached.commit, cached.method, cached.reverted
	}

	hc.ensureRecentHead(ctx)

	lowerFull := strings.ToLower(commitSha)
	shortSha := lowerFull
	if len(shortSha) > 7 {
		shortSha = shortSha[:7]
	}

	// Heuristic 1: commit message reference in commits strictly after commitSha
	for _, msg := range hc.recentMsgs {
		if msg.SHA == commitSha {
			continue
		}
		if strings.Contains(msg.LowerBody, "this reverts commit "+lowerFull) ||
			strings.Contains(msg.LowerBody, "this reverts commit "+shortSha) {
			if isAnc, err := hc.runner.IsAncestor(ctx, RunOptions{Dir: hc.repoDir}, commitSha, msg.SHA); err == nil && isAnc {
				entry := revertCacheEntry{commit: msg.SHA, method: "message", reverted: true}
				hc.revertCache[commitSha] = entry
				return entry.commit, entry.method, true
			}
		}
	}

	// Heuristic 2: batch inverse patch-id lookup (1 streaming git log + 1 git patch-id per analysis)
	hc.ensureReversePatchIDs(ctx)
	origPID, seen := hc.origPatchIDs[commitSha]
	if !hc.origPatchSeen[commitSha] {
		hc.origPatchSeen[commitSha] = true
		if pid, ok := hc.runner.commitPatchID(ctx, hc.repoDir, commitSha, false); ok {
			origPID = pid
			hc.origPatchIDs[commitSha] = pid
		}
		seen = origPID != ""
	} else {
		seen = origPID != ""
	}
	if seen {
		for _, candSha := range hc.reversePatchIDs[origPID] {
			if candSha == commitSha {
				continue
			}
			if isAnc, err := hc.runner.IsAncestor(ctx, RunOptions{Dir: hc.repoDir}, commitSha, candSha); err == nil && isAnc {
				entry := revertCacheEntry{commit: candSha, method: "patch-id", reverted: true}
				hc.revertCache[commitSha] = entry
				return entry.commit, entry.method, true
			}
		}
	}

	hc.revertCache[commitSha] = revertCacheEntry{}
	return "", "", false
}
