package drift

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/gitx"
)

// PruneOptions controls `git syspec prune`.
type PruneOptions struct {
	DryRun bool
	All    bool
}

// PruneEntry describes a single proposal artifact or local branch inspected by prune.
type PruneEntry struct {
	SpecPath  string `json:"specPath,omitempty"`
	Branch    string `json:"branch,omitempty"`
	PatchPath string `json:"patchPath,omitempty"`
	MetaPath  string `json:"metaPath,omitempty"`
	CommitSHA string `json:"commitSha,omitempty"`
	Reason    string `json:"reason"` // "merged", "corrupted", "orphaned", "all", "open", "branch-in-use"
}

// PruneResult summarizes removed and preserved local proposal artifacts/branches.
type PruneResult struct {
	DryRun  bool         `json:"dryRun"`
	Removed []PruneEntry `json:"removed"`
	Kept    []PruneEntry `json:"kept"`
}

// PruneProposals cleans up local proposal artifacts in <codeGitDir>/syspec/proposals/
// and local refs/heads/syspec/* branches in specsRepoDir that are already merged into
// resolvedCommit (or corrupted/orphaned), or all of them when opts.All is true.
func PruneProposals(
	ctx context.Context,
	runner *gitx.Runner,
	codeGitDir string,
	specsMode string,
	specsRepoDir string,
	resolvedCommit string,
	opts PruneOptions,
) *PruneResult {
	res := &PruneResult{
		DryRun:  opts.DryRun,
		Removed: []PruneEntry{},
		Kept:    []PruneEntry{},
	}

	var repoOpts gitx.RunOptions
	if specsMode == config.ModeRemote {
		repoOpts.GitDir = specsRepoDir
	} else {
		repoOpts.Dir = specsRepoDir
	}

	// Collect local refs/heads/syspec/* branches
	localBranches := make(map[string]string) // branchShort -> commitSha
	if specsRepoDir != "" {
		if out, err := runner.Run(ctx, repoOpts, "for-each-ref", "--format=%(refname:short)%09%(objectname)", "refs/heads/syspec/"); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(out.Stdout)), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				parts := strings.SplitN(line, "\t", 2)
				sha := ""
				if len(parts) > 1 {
					sha = strings.TrimSpace(parts[1])
				}
				localBranches[parts[0]] = sha
			}
		}
	}

	// Check current checked-out branch in embedded mode so we never delete an active HEAD branch
	var activeEmbeddedBranch string
	if specsMode == config.ModeEmbedded && specsRepoDir != "" {
		if sCtx, err := runner.ResolveRepoContext(ctx, specsRepoDir); err == nil {
			activeEmbeddedBranch = sCtx.HeadBranch
		}
	}

	isMerged := func(commitSHA string) bool {
		if specsRepoDir == "" || resolvedCommit == "" || commitSHA == "" {
			return false
		}
		anc, err := runner.IsAncestor(ctx, repoOpts, commitSHA, resolvedCommit)
		return err == nil && anc
	}

	deleteBranchRef := func(branch string) bool {
		if branch == "" || specsRepoDir == "" {
			return true
		}
		if specsMode == config.ModeEmbedded && branch == activeEmbeddedBranch {
			return false
		}
		if _, inUse := runner.CheckBranchInUse(ctx, specsRepoDir, branch, ""); inUse {
			return false
		}
		if !opts.DryRun {
			_, _ = runner.Run(ctx, repoOpts, "update-ref", "-d", "refs/heads/"+branch)
		}
		return true
	}

	handledBranches := make(map[string]bool)
	referencedPatches := make(map[string]bool)

	// 1. Inspect metadata files in <codeGitDir>/syspec/proposals/*.json
	pDir := ProposalsDir(codeGitDir)
	if entries, err := os.ReadDir(pDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			metaPath := filepath.Join(pDir, e.Name())
			raw, rErr := os.ReadFile(metaPath)
			if rErr != nil {
				continue
			}
			var meta ProposalMeta
			if jErr := json.Unmarshal(raw, &meta); jErr != nil {
				// Corrupted metadata file -> prune
				if !opts.DryRun {
					_ = os.Remove(metaPath)
				}
				res.Removed = append(res.Removed, PruneEntry{
					MetaPath: metaPath,
					Reason:   "corrupted",
				})
				continue
			}

			if meta.PatchPath != "" {
				referencedPatches[filepath.Clean(meta.PatchPath)] = true
			}
			if meta.Branch != "" {
				handledBranches[meta.Branch] = true
			}

			commitSHA := meta.CommitSHA
			if bSha, ok := localBranches[meta.Branch]; ok && bSha != "" {
				commitSHA = bSha
			}

			entry := PruneEntry{
				SpecPath:  meta.SpecPath,
				Branch:    meta.Branch,
				PatchPath: meta.PatchPath,
				MetaPath:  metaPath,
				CommitSHA: commitSHA,
			}

			shouldRemove := false
			if opts.All {
				shouldRemove = true
				entry.Reason = "all"
			} else if isMerged(commitSHA) {
				shouldRemove = true
				entry.Reason = "merged"
			} else if meta.Branch != "" && localBranches[meta.Branch] == "" {
				// Local branch gone; check if remote origin/<branch> still exists
				_, remErr := runner.Run(ctx, repoOpts, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+meta.Branch)
				if remErr != nil && (meta.PatchPath == "" || fileMissing(meta.PatchPath)) {
					shouldRemove = true
					entry.Reason = "orphaned"
				}
			}

			if shouldRemove {
				if meta.Branch != "" && localBranches[meta.Branch] != "" {
					if !deleteBranchRef(meta.Branch) {
						entry.Reason = "branch-in-use"
						res.Kept = append(res.Kept, entry)
						continue
					}
				}
				if !opts.DryRun {
					_ = os.Remove(metaPath)
					if meta.PatchPath != "" {
						_ = os.Remove(meta.PatchPath)
					}
				}
				res.Removed = append(res.Removed, entry)
			} else {
				entry.Reason = "open"
				res.Kept = append(res.Kept, entry)
			}
		}

		// 2. Inspect orphan *.patch files without matching .json metadata
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".patch") {
				continue
			}
			patchPath := filepath.Clean(filepath.Join(pDir, e.Name()))
			if referencedPatches[patchPath] {
				continue
			}
			if !opts.DryRun {
				_ = os.Remove(patchPath)
			}
			res.Removed = append(res.Removed, PruneEntry{
				PatchPath: patchPath,
				Reason:    "orphaned",
			})
		}
	}

	// 3. Inspect remaining local refs/heads/syspec/* branches without local metadata
	for branch, sha := range localBranches {
		if handledBranches[branch] {
			continue
		}
		entry := PruneEntry{
			Branch:    branch,
			CommitSHA: sha,
		}
		shouldRemove := false
		if opts.All {
			shouldRemove = true
			entry.Reason = "all"
		} else if isMerged(sha) {
			shouldRemove = true
			entry.Reason = "merged"
		}
		if shouldRemove {
			if !deleteBranchRef(branch) {
				entry.Reason = "branch-in-use"
				res.Kept = append(res.Kept, entry)
				continue
			}
			res.Removed = append(res.Removed, entry)
		} else {
			entry.Reason = "open"
			res.Kept = append(res.Kept, entry)
		}
	}

	sortPruneEntries(res.Removed)
	sortPruneEntries(res.Kept)
	return res
}

func sortPruneEntries(items []PruneEntry) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Branch != items[j].Branch {
			return items[i].Branch < items[j].Branch
		}
		if items[i].SpecPath != items[j].SpecPath {
			return items[i].SpecPath < items[j].SpecPath
		}
		return items[i].PatchPath < items[j].PatchPath
	})
}

func fileMissing(p string) bool {
	_, err := os.Stat(p)
	return os.IsNotExist(err)
}
