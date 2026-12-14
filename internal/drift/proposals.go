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

// OpenProposal describes a pending spec proposal detected via branch or local patch
// to prevent cross-session agent loops.
type OpenProposal struct {
	SpecPath       string `json:"specPath,omitempty"`
	Branch         string `json:"branch,omitempty"`
	PatchPath      string `json:"patchPath,omitempty"`
	BaseSpecSHA256 string `json:"baseSpecSha256,omitempty"`
	CommitSHA      string `json:"commitSha,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	Source         string `json:"source"` // "branch", "patch", "branch+patch"
}

// ProposalsDir returns the local metadata/patch directory inside code repo's git dir.
func ProposalsDir(codeGitDir string) string {
	return filepath.Join(codeGitDir, "syspec", "proposals")
}

// ProposalMeta is stored alongside each local patch file in <git-dir>/syspec/proposals/.
type ProposalMeta struct {
	SpecPath       string `json:"specPath"`
	Branch         string `json:"branch"`
	PatchPath      string `json:"patchPath"`
	BaseSpecSHA256 string `json:"baseSpecSha256"`
	CommitSHA      string `json:"commitSha,omitempty"`
	CreatedAt      string `json:"createdAt"`
	Mode           string `json:"mode"`
}

// DiscoverOpenProposals scans both `syspec/*` branches in specsRepoDir and local
// proposal artifacts in `<codeGitDir>/syspec/proposals/` for cross-session continuity.
// Proposals whose commitSha is already an ancestor of resolvedCommit (i.e. merged) are filtered out.
func DiscoverOpenProposals(
	ctx context.Context,
	runner *gitx.Runner,
	codeGitDir string,
	specsMode string,
	specsRepoDir string,
	resolvedCommit string,
) []OpenProposal {
	byBranch := make(map[string]*OpenProposal)
	var patchOnly []OpenProposal

	// 1. Scan local proposal metadata/patch files
	pDir := ProposalsDir(codeGitDir)
	if entries, err := os.ReadDir(pDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			raw, rErr := os.ReadFile(filepath.Join(pDir, e.Name()))
			if rErr != nil {
				continue
			}
			var meta ProposalMeta
			if jErr := json.Unmarshal(raw, &meta); jErr != nil {
				continue
			}
			// Verify patch file still exists
			if meta.PatchPath != "" {
				if _, statErr := os.Stat(meta.PatchPath); statErr != nil {
					meta.PatchPath = ""
				}
			}
			op := OpenProposal{
				SpecPath:       meta.SpecPath,
				Branch:         meta.Branch,
				PatchPath:      meta.PatchPath,
				BaseSpecSHA256: meta.BaseSpecSHA256,
				CommitSHA:      meta.CommitSHA,
				CreatedAt:      meta.CreatedAt,
				Source:         "patch",
			}
			if op.Branch != "" {
				cp := op
				byBranch[op.Branch] = &cp
			} else if op.PatchPath != "" {
				patchOnly = append(patchOnly, op)
			}
		}
	}

	// 2. Scan syspec/* branches in specs-repo (bare cache for remote, working repo for embedded)
	if specsRepoDir != "" {
		var opts gitx.RunOptions
		if specsMode == config.ModeRemote {
			opts.GitDir = specsRepoDir
		} else {
			opts.Dir = specsRepoDir
		}
		res, err := runner.Run(ctx, opts, "for-each-ref", "--format=%(refname:short)%09%(objectname)", "refs/heads/syspec/", "refs/remotes/origin/syspec/")
		if err == nil && len(res.Stdout) > 0 {
			for _, line := range strings.Split(strings.TrimSpace(string(res.Stdout)), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				parts := strings.SplitN(line, "\t", 2)
				refShort := strings.TrimPrefix(parts[0], "origin/")
				sha := ""
				if len(parts) > 1 {
					sha = strings.TrimSpace(parts[1])
				}
				if existing, ok := byBranch[refShort]; ok {
					existing.Source = "branch+patch"
					if sha != "" {
						existing.CommitSHA = sha
					}
				} else {
					byBranch[refShort] = &OpenProposal{
						Branch:    refShort,
						CommitSHA: sha,
						Source:    "branch",
					}
				}
			}
		}
	}

	var repoOpts gitx.RunOptions
	if specsMode == config.ModeRemote {
		repoOpts.GitDir = specsRepoDir
	} else {
		repoOpts.Dir = specsRepoDir
	}
	isAlreadyMerged := func(commitSHA string) bool {
		if specsRepoDir == "" || resolvedCommit == "" || commitSHA == "" {
			return false
		}
		merged, err := runner.IsAncestor(ctx, repoOpts, commitSHA, resolvedCommit)
		return err == nil && merged
	}

	out := make([]OpenProposal, 0, len(byBranch)+len(patchOnly))
	for _, op := range byBranch {
		if isAlreadyMerged(op.CommitSHA) {
			continue
		}
		out = append(out, *op)
	}
	for _, op := range patchOnly {
		if isAlreadyMerged(op.CommitSHA) {
			continue
		}
		out = append(out, op)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Branch != out[j].Branch {
			return out[i].Branch < out[j].Branch
		}
		if out[i].SpecPath != out[j].SpecPath {
			return out[i].SpecPath < out[j].SpecPath
		}
		return out[i].PatchPath < out[j].PatchPath
	})
	return out
}
