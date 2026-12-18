package drift

import (
	"context"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/agentmd"
	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

// SpecDriftItem reports the evaluated synchronization state of a single specification.
type SpecDriftItem struct {
	SpecPath         string               `json:"specPath"`
	Kind             string               `json:"kind,omitempty"`
	Status           string               `json:"status"`
	Signals          []string             `json:"signals,omitempty"`
	ExpectedSHA256   string               `json:"expectedSha256,omitempty"`
	CurrentSHA256    string               `json:"currentSha256,omitempty"`
	CommitSHA        string               `json:"commitSha,omitempty"`
	Branch           string               `json:"branch,omitempty"`
	TargetRepos      []string             `json:"targetRepos,omitempty"`
	Building         *config.BuildingInfo `json:"building,omitempty"`
	FromPath         string               `json:"fromPath,omitempty"`
	ToPath           string               `json:"toPath,omitempty"`
	ActualCasePath   string               `json:"actualCasePath,omitempty"`
	ShiftedFiles     []string             `json:"shiftedFiles,omitempty"`
	RevertingCommit  string               `json:"revertingCommit,omitempty"`
	RevertedByMethod string               `json:"revertedByMethod,omitempty"`
	LFSPointer       bool                 `json:"lfsPointer,omitempty"`
}

// Report is the complete structured output of `git syspec drift`.
type Report struct {
	Mode              string           `json:"mode"`
	CodeRepoURL       string           `json:"codeRepoUrl,omitempty"`
	RepoScope         string           `json:"repoScope,omitempty"`
	SkippedOtherRepos int              `json:"skippedOtherRepos,omitempty"`
	PinnedRef         string           `json:"pinnedRef,omitempty"`
	ResolvedCommit    string           `json:"resolvedCommit,omitempty"`
	UpdateAvailable   bool             `json:"updateAvailable"`
	UpstreamLatest    string           `json:"upstreamLatest,omitempty"`
	RefDiverged       bool             `json:"refDiverged"`
	HasBlockingDrift  bool             `json:"hasBlockingDrift"`
	CodeRepoDirty     gitx.DirtyState  `json:"codeRepoDirty"`
	SpecsDirty        *gitx.DirtyState `json:"specsDirty,omitempty"`
	Specs             []SpecDriftItem  `json:"specs"`
	OpenProposals     []OpenProposal   `json:"openProposals"`
	Warnings          []errs.Warning   `json:"-"`
}

// AnalyzeOptions controls optional drift evaluation behavior.
type AnalyzeOptions struct {
	StrictHeuristics bool
	FailOnUnknown    bool
	StatusFilter     []string
	SpecFilters      []string // Optional positional spec queries (path, unique short name, or SHA prefix)
	RepoScope        string   // "", "all", or "this-repo" (overrides cfg.RepoScope when non-empty)
	BranchFilter     string   // Optional display-only filter by implementation or building branch
}

// Analyze compares the indexed specifications against `.syspec.json` mappings and Git history.
func Analyze(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	indexRes *specs.IndexResult,
	opts ...AnalyzeOptions,
) (*Report, error) {
	var opt AnalyzeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	effectiveRepoScope := strings.ToLower(strings.TrimSpace(opt.RepoScope))
	if effectiveRepoScope == "" {
		effectiveRepoScope = strings.ToLower(strings.TrimSpace(cfg.RepoScope))
	}
	if effectiveRepoScope == "" {
		effectiveRepoScope = config.RepoScopeAll
	}
	codeRepoURL, _ := specs.CanonicalRepoURL(runner.OriginURL(ctx, codeCtx.TopLevel))

	rep := &Report{
		Mode:            cfg.Specs.Mode,
		CodeRepoURL:     codeRepoURL,
		RepoScope:       effectiveRepoScope,
		PinnedRef:       cfg.Specs.PinnedRef,
		ResolvedCommit:  indexRes.ResolvedCommit,
		UpdateAvailable: indexRes.UpdateAvailable,
		UpstreamLatest:  indexRes.UpstreamLatest,
		RefDiverged:     indexRes.RefDiverged,
		CodeRepoDirty:   codeCtx.Dirty,
		SpecsDirty:      indexRes.SpecsDirty,
		Specs:           []SpecDriftItem{},
		OpenProposals:   []OpenProposal{},
	}
	rep.Warnings = append(rep.Warnings, indexRes.Warnings...)

	// Repo-level warnings
	if codeCtx.UnbornHead {
		rep.Warnings = append(rep.Warnings, errs.Warning{
			Code:    errs.WarnUnbornHead,
			Message: "code repository has no commits yet (unborn HEAD)",
		})
	} else if codeCtx.DetachedHead {
		rep.Warnings = append(rep.Warnings, errs.Warning{
			Code:    errs.WarnDetachedHead,
			Message: "code repository HEAD is detached; commits are not anchored to a named branch",
		})
	}

	if codeCtx.SparseCheckout {
		rep.Warnings = append(rep.Warnings, errs.Warning{
			Code:    errs.WarnSparseCheckoutActive,
			Message: "sparse-checkout is active in the code repository",
		})
	}

	// Check AGENTS.md (or configured agentFile / multi-agent agentFiles) managed block presence
	var agentTargets []string
	if len(cfg.AgentFiles) > 0 {
		seenAgent := make(map[string]struct{}, len(cfg.AgentFiles)+1)
		for _, f := range cfg.AgentFiles {
			if _, dup := seenAgent[f]; !dup {
				seenAgent[f] = struct{}{}
				agentTargets = append(agentTargets, f)
			}
		}
		if cfg.AgentFile != "" {
			if _, dup := seenAgent[cfg.AgentFile]; !dup {
				agentTargets = append(agentTargets, cfg.AgentFile)
			}
		}
		sort.Strings(agentTargets)
	} else {
		agentTargets = []string{cfg.AgentFile}
	}
	for _, targetFile := range agentTargets {
		hasAgentBlock, ambiguousAgent, resolvedAgentFile, _ := agentmd.InspectMarkersForFile(codeCtx.TopLevel, targetFile)
		if ambiguousAgent {
			rep.Warnings = append(rep.Warnings, errs.Warning{
				Code:    errs.ErrAgentMarkersAmbiguous,
				Message: resolvedAgentFile + " contains ambiguous syspec:start/syspec:end markers",
				Details: map[string]any{"agentFile": resolvedAgentFile},
			})
		} else if !hasAgentBlock {
			rep.Warnings = append(rep.Warnings, errs.Warning{
				Code:    errs.WarnAgentBlockMissing,
				Message: resolvedAgentFile + " is missing the managed syspec:start/syspec:end block; run 'git syspec init'",
				Details: map[string]any{"agentFile": resolvedAgentFile},
			})
		}
	}

	// Resolve optional baseBranch once and build amortized Git HistoryCache for all mappings
	var baseBranchSHA string
	var hasBaseBranch bool
	if cfg.BaseBranch != "" && !codeCtx.UnbornHead {
		baseBranchSHA, hasBaseBranch = runner.ResolveBaseBranchRef(ctx, codeCtx.TopLevel, cfg.BaseBranch)
	}
	var histCache *gitx.HistoryCache
	if !codeCtx.UnbornHead {
		histCache = runner.NewHistoryCache(codeCtx.TopLevel, codeCtx.HeadSHA, baseBranchSHA)
	}

	// Index current specs by path and track unmapped candidates for SPEC_MOVED detection
	indexedByPath := make(map[string]specs.IndexedSpec, len(indexRes.Specs))
	for _, s := range indexRes.Specs {
		indexedByPath[s.SpecPath] = s
	}
	mappedByPath := make(map[string]config.Mapping, len(cfg.Mappings))
	for _, m := range cfg.Mappings {
		mappedByPath[m.SpecPath] = m
	}

	// Unmapped specs grouped by SHA-256 to detect pure renames (SPEC_MOVED)
	unmappedBySHA := make(map[string][]specs.IndexedSpec)
	for _, s := range indexRes.Specs {
		if _, mapped := mappedByPath[s.SpecPath]; !mapped {
			unmappedBySHA[s.SpecSHA256] = append(unmappedBySHA[s.SpecSHA256], s)
		}
	}
	consumedMovedTargets := make(map[string]bool)

	currentFilterFP := cfg.Specs.Filters.Fingerprint()
	submoduleWarned := false

	// Evaluate every registered mapping
	for _, m := range cfg.Mappings {
		// Check if mapped code files intersect a submodule
		if !submoduleWarned && len(codeCtx.Submodules) > 0 {
			for _, f := range m.Files {
				if sub, hit := gitx.IntersectsSubmodule(f, codeCtx.Submodules); hit {
					submoduleWarned = true
					rep.Warnings = append(rep.Warnings, errs.Warning{
						Code:    errs.WarnSubmodulePresent,
						Message: "mapped code files intersect a Git submodule",
						Details: map[string]any{"submodule": sub, "specPath": m.SpecPath},
					})
					break
				}
			}
		}

		// Case mismatch on case-insensitive FS takes explicit precedence
		if actualCase, isMismatch := indexRes.CaseMismatches[m.SpecPath]; isMismatch {
			item := SpecDriftItem{
				SpecPath:       m.SpecPath,
				Kind:           m.Kind,
				Status:         errs.StatusCaseMismatch,
				ExpectedSHA256: m.SpecSHA256,
				CommitSHA:      m.CommitSHA,
				Branch:         m.Branch,
				ActualCasePath: actualCase,
			}
			if cur, ok := indexedByPath[actualCase]; ok {
				item.CurrentSHA256 = cur.SpecSHA256
				consumedMovedTargets[actualCase] = true
			} else if cur, ok := indexedByPath[m.SpecPath]; ok {
				item.CurrentSHA256 = cur.SpecSHA256
			}
			rep.Specs = append(rep.Specs, item)
			continue
		}

		cur, exists := indexedByPath[m.SpecPath]
		if !exists {
			// Check if hidden by sparse-checkout rather than actually removed
			if indexRes.SparseHiddenPaths != nil && indexRes.SparseHiddenPaths[m.SpecPath] {
				rep.Warnings = append(rep.Warnings, errs.Warning{
					Code:    errs.WarnSparseCheckoutActive,
					Message: "spec path is not materialized on disk due to sparse-checkout",
					Details: map[string]any{"specPath": m.SpecPath},
				})
				rep.Specs = append(rep.Specs, SpecDriftItem{
					SpecPath:       m.SpecPath,
					Kind:           m.Kind,
					Status:         errs.StatusAligned,
					Signals:        []string{errs.WarnSparseCheckoutActive},
					ExpectedSHA256: m.SpecSHA256,
					CommitSHA:      m.CommitSHA,
					Branch:         m.Branch,
				})
				continue
			}

			// Detect pure rename (SPEC_MOVED): identical specSha256 at a new unmapped path
			cands := unmappedBySHA[m.SpecSHA256]
			var movedTarget *specs.IndexedSpec
			for i := range cands {
				if !consumedMovedTargets[cands[i].SpecPath] {
					movedTarget = &cands[i]
					break
				}
			}
			if movedTarget != nil {
				consumedMovedTargets[movedTarget.SpecPath] = true
				rep.Specs = append(rep.Specs, SpecDriftItem{
					SpecPath:       m.SpecPath,
					Kind:           movedTarget.Kind,
					Status:         errs.StatusSpecMoved,
					ExpectedSHA256: m.SpecSHA256,
					CurrentSHA256:  movedTarget.SpecSHA256,
					CommitSHA:      m.CommitSHA,
					Branch:         m.Branch,
					FromPath:       m.SpecPath,
					ToPath:         movedTarget.SpecPath,
					LFSPointer:     movedTarget.IsLFSPointer,
				})
				continue
			}

			// Otherwise genuinely removed
			rep.Specs = append(rep.Specs, SpecDriftItem{
				SpecPath:       m.SpecPath,
				Kind:           m.Kind,
				Status:         errs.StatusSpecRemoved,
				ExpectedSHA256: m.SpecSHA256,
				CommitSHA:      m.CommitSHA,
				Branch:         m.Branch,
			})
			continue
		}

		// Spec exists at exact registered path
		item := SpecDriftItem{
			SpecPath:       m.SpecPath,
			Kind:           cur.Kind,
			Status:         errs.StatusAligned,
			ExpectedSHA256: m.SpecSHA256,
			CurrentSHA256:  cur.SpecSHA256,
			CommitSHA:      m.CommitSHA,
			Branch:         m.Branch,
			TargetRepos:    cur.TargetRepos,
			LFSPointer:     cur.IsLFSPointer,
		}

		if cur.IsLFSPointer {
			item.Signals = append(item.Signals, errs.WarnLFSPointerDetected)
		}

		// Check building status, filter fingerprint change, spec content drift, or unmapped (UNKNOWN)
		filterChanged := m.FilterFingerprint != "" && m.FilterFingerprint != currentFilterFP
		isBuilding := m.Status == config.MappingStatusBuilding && m.Building != nil
		if isBuilding {
			bCopy := *m.Building
			item.Status = errs.StatusBuilding
			item.Building = &bCopy
			targetSHA := m.Building.TargetSpecSHA256
			if targetSHA == "" {
				targetSHA = m.SpecSHA256
			}
			if targetSHA != "" && cur.SpecSHA256 != targetSHA {
				item.Signals = append(item.Signals, errs.StatusSpecDrift)
			}
			if filterChanged {
				item.Signals = append(item.Signals, errs.StatusFilterChanged)
			}
		} else if m.CommitSHA == "" {
			item.Status = errs.StatusUnknown
		} else if filterChanged && cur.SpecSHA256 != m.SpecSHA256 {
			item.Status = errs.StatusFilterChanged
		} else if filterChanged {
			item.Status = errs.StatusFilterChanged
		} else if cur.SpecSHA256 != m.SpecSHA256 {
			item.Status = errs.StatusSpecDrift
		}

		// Verify commit reachability and heuristic signals when mapped to a commit
		if m.CommitSHA != "" {
			reachable := false
			if histCache != nil {
				reachable = histCache.IsAncestorOfHead(ctx, m.CommitSHA)
			}

			if !reachable {
				if codeCtx.IsShallow {
					if item.Status == errs.StatusAligned {
						item.Status = errs.StatusShallowHistory
					} else {
						item.Signals = append(item.Signals, errs.StatusShallowHistory)
					}
				} else {
					if item.Status == errs.StatusAligned {
						item.Status = errs.StatusCommitOrphaned
					} else {
						item.Signals = append(item.Signals, errs.StatusCommitOrphaned)
					}
				}
			} else {
				// Informational: UNMERGED_COMMIT when baseBranch is configured
				if hasBaseBranch && histCache != nil {
					if inBase, ok := histCache.IsAncestorOfBase(ctx, m.CommitSHA); ok && !inBase {
						item.Signals = append(item.Signals, errs.StatusUnmergedCommit)
					}
				}

				// Heuristic (non-blocking by default, blocking with --strict-heuristics): CODE_SHIFTED
				if item.Status == errs.StatusAligned && histCache != nil && (len(m.Files) > 0 || len(m.WatchedFiles) > 0) {
					modifiedAfter, modErr := histCache.FilesModifiedAfterCommit(ctx, m.CommitSHA)
					if modErr == nil && len(modifiedAfter) > 0 {
						effectiveShared := make([]string, 0, len(cfg.SharedFiles)+len(m.SharedFiles))
						effectiveShared = append(effectiveShared, cfg.SharedFiles...)
						effectiveShared = append(effectiveShared, m.SharedFiles...)

						mappedSet := make(map[string]struct{}, len(m.Files))
						for _, f := range m.Files {
							mappedSet[f] = struct{}{}
						}

						var shifted []string
						for modPath := range modifiedAfter {
							if canon.MatchesSharedRules(effectiveShared, modPath) {
								continue
							}
							_, inFiles := mappedSet[modPath]
							if inFiles || (len(m.WatchedFiles) > 0 && canon.MatchesAny(m.WatchedFiles, modPath)) {
								shifted = append(shifted, modPath)
							}
						}
						if len(shifted) > 0 {
							sort.Strings(shifted)
							item.ShiftedFiles = shifted
							item.Signals = append(item.Signals, errs.StatusCodeShifted)
						}
					}
				}

				// Heuristic (non-blocking): REVERTED_COMMIT (amortized via HistoryCache)
				if histCache != nil {
					if revCommit, revMethod, reverted := histCache.DetectRevertedCommit(ctx, m.CommitSHA); reverted {
						item.RevertingCommit = revCommit
						item.RevertedByMethod = revMethod
						item.Signals = append(item.Signals, errs.StatusRevertedCommit)
					}
				}
			}
		}

		rep.Specs = append(rep.Specs, item)
	}

	// Add unmapped (newly discovered) specs as UNKNOWN (skipping specs targeting only other repos under repoScope=this-repo)
	for _, s := range indexRes.Specs {
		if _, mapped := mappedByPath[s.SpecPath]; mapped {
			continue
		}
		if consumedMovedTargets[s.SpecPath] {
			continue
		}
		if effectiveRepoScope == config.RepoScopeThisRepo && codeRepoURL != "" && len(s.TargetRepos) > 0 && !containsRepoURL(s.TargetRepos, codeRepoURL) {
			rep.SkippedOtherRepos++
			continue
		}
		item := SpecDriftItem{
			SpecPath:      s.SpecPath,
			Kind:          s.Kind,
			Status:        errs.StatusUnknown,
			CurrentSHA256: s.SpecSHA256,
			TargetRepos:   s.TargetRepos,
			LFSPointer:    s.IsLFSPointer,
		}
		if s.IsLFSPointer {
			item.Signals = append(item.Signals, errs.WarnLFSPointerDetected)
		}
		rep.Specs = append(rep.Specs, item)
	}

	// Deterministic ordering of spec items
	sort.Slice(rep.Specs, func(i, j int) bool {
		return rep.Specs[i].SpecPath < rep.Specs[j].SpecPath
	})

	// Optional positional spec filters (e.g. `git syspec drift auth`) narrow evaluation to matching specs.
	if len(opt.SpecFilters) > 0 {
		cands := make([]config.SpecCandidate, 0, len(rep.Specs))
		for _, item := range rep.Specs {
			sha := item.CurrentSHA256
			if sha == "" {
				sha = item.ExpectedSHA256
			}
			cands = append(cands, config.SpecCandidate{
				SpecPath:   item.SpecPath,
				Kind:       item.Kind,
				SpecSHA256: sha,
			})
		}
		allowedPaths := make(map[string]struct{}, len(opt.SpecFilters))
		for _, q := range opt.SpecFilters {
			matched, rErr := config.ResolveSpec(cands, q, "")
			if rErr != nil {
				return nil, rErr
			}
			allowedPaths[matched.SpecPath] = struct{}{}
		}
		filtered := make([]SpecDriftItem, 0, len(allowedPaths))
		for _, item := range rep.Specs {
			if _, ok := allowedPaths[item.SpecPath]; ok {
				filtered = append(filtered, item)
			}
		}
		rep.Specs = filtered
	}

	// Discover open proposals for cross-session anti-loop continuity (auto-filtering proposals already merged into resolvedCommit)
	rep.OpenProposals = DiscoverOpenProposals(ctx, runner, codeCtx.GitDir, cfg.Specs.Mode, indexRes.SpecsRepoDir, indexRes.ResolvedCommit)

	// Determine whether blocking drift exists globally (drives exit code 2 on --fail-on-drift)
	if rep.RefDiverged {
		rep.HasBlockingDrift = true
	}
	for _, item := range rep.Specs {
		if errs.IsBlockingDriftStatus(item.Status) {
			rep.HasBlockingDrift = true
			break
		}
		if opt.FailOnUnknown && item.Status == errs.StatusUnknown {
			rep.HasBlockingDrift = true
			break
		}
		if opt.StrictHeuristics {
			for _, sig := range item.Signals {
				if sig == errs.StatusCodeShifted || sig == errs.StatusRevertedCommit {
					rep.HasBlockingDrift = true
					break
				}
			}
			if rep.HasBlockingDrift {
				break
			}
		}
	}

	// Apply optional display-only --status and --branch filters after global HasBlockingDrift is computed
	if len(opt.StatusFilter) > 0 {
		allowed := make(map[string]struct{}, len(opt.StatusFilter))
		for _, st := range opt.StatusFilter {
			allowed[st] = struct{}{}
		}
		filtered := make([]SpecDriftItem, 0, len(rep.Specs))
		for _, item := range rep.Specs {
			if _, ok := allowed[item.Status]; ok {
				filtered = append(filtered, item)
			}
		}
		rep.Specs = filtered
	}
	if bf := strings.TrimSpace(opt.BranchFilter); bf != "" {
		filtered := make([]SpecDriftItem, 0, len(rep.Specs))
		for _, item := range rep.Specs {
			effBranch := item.Branch
			if item.Building != nil && item.Building.Branch != "" {
				effBranch = item.Building.Branch
			}
			if strings.EqualFold(effBranch, bf) {
				filtered = append(filtered, item)
			}
		}
		rep.Specs = filtered
	}

	return rep, nil
}

func containsRepoURL(repos []string, target string) bool {
	for _, r := range repos {
		if strings.EqualFold(r, target) {
			return true
		}
	}
	return false
}
