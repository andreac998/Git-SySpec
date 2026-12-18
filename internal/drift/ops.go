package drift

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

// MarkOptions configures `MarkSpec`.
type MarkOptions struct {
	Spec         string
	Commit       string
	Branch       string
	Files        []string
	FilesMode    string // "replace" or "merge"
	Watch        []string
	SharedFiles  []string
	Stage        bool
	CommitConfig bool
	ForceUnlock  bool
}

// MarkResult is the structured output of `git syspec mark` and MCP `syspec_mark`.
type MarkResult struct {
	SpecPath        string         `json:"specPath"`
	SpecSHA256      string         `json:"specSha256"`
	CommitSHA       string         `json:"commitSha"`
	Branch          string         `json:"branch,omitempty"`
	MarkedAt        string         `json:"markedAt"`
	MergeCommit     bool           `json:"mergeCommit"`
	FilesMode       string         `json:"filesMode"`
	Files           []string       `json:"files"`
	WatchedFiles    []string       `json:"watchedFiles"`
	Staged          bool           `json:"staged"`
	Committed       bool           `json:"committed,omitempty"`
	ConfigCommitSHA string         `json:"configCommitSha,omitempty"`
	ConfigDirty     bool           `json:"configDirty"`
	Warnings        []errs.Warning `json:"-"`
}

// BatchMarkOptions configures marking multiple specs or `--all-building` in one atomic operation.
type BatchMarkOptions struct {
	Specs        []string
	AllBuilding  bool
	Commit       string
	Branch       string
	Files        []string
	FilesMode    string
	Watch        []string
	SharedFiles  []string
	Stage        bool
	CommitConfig bool
	ForceUnlock  bool
}

// BatchMarkResult is the structured output when marking multiple specs or `--all-building`.
type BatchMarkResult struct {
	Count           int            `json:"count"`
	CommitSHA       string         `json:"commitSha"`
	Branch          string         `json:"branch,omitempty"`
	Results         []*MarkResult  `json:"results"`
	Staged          bool           `json:"staged"`
	Committed       bool           `json:"committed,omitempty"`
	ConfigCommitSHA string         `json:"configCommitSha,omitempty"`
	ConfigDirty     bool           `json:"configDirty"`
	Warnings        []errs.Warning `json:"-"`
}

// UnmarkOptions configures removing specification mappings from `.syspec.json`.
type UnmarkOptions struct {
	Specs         []string
	RemoveMissing bool
	Stage         bool
	CommitConfig  bool
	ForceUnlock   bool
}

// UnmarkResult is the structured output of `git syspec mark --remove` / `--remove-missing`.
type UnmarkResult struct {
	Removed         []string       `json:"removed"`
	Count           int            `json:"count"`
	Staged          bool           `json:"staged"`
	Committed       bool           `json:"committed,omitempty"`
	ConfigCommitSHA string         `json:"configCommitSha,omitempty"`
	ConfigDirty     bool           `json:"configDirty"`
	Warnings        []errs.Warning `json:"-"`
}

// UnmarkSpecs removes explicit specification mappings and/or all mappings whose specs no longer exist
// in the specs tree (`SPEC_REMOVED`) in one atomic `.syspec.json` update.
func UnmarkSpecs(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts UnmarkOptions,
) (*UnmarkResult, error) {
	if !opts.RemoveMissing && len(opts.Specs) == 0 {
		return nil, errs.New(errs.ErrInvalidArgument, "specify at least one spec to remove or pass --remove-missing")
	}
	for _, s := range opts.Specs {
		if err := security.ValidateSpecArg(s); err != nil {
			return nil, err
		}
	}

	var warnings []errs.Warning
	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "mark-remove", opts.ForceUnlock, lock.DefaultTTL)
	if err != nil {
		return nil, err
	}
	defer fl.Release()
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale repository lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, err
	}

	toRemoveSet := make(map[string]struct{})
	if opts.RemoveMissing {
		var idxRes *specs.IndexResult
		if cfg.Specs.Mode == config.ModeRemote {
			idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, false, opts.ForceUnlock)
		} else {
			idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
		}
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, idxRes.Warnings...)
		// Reuse the drift engine so only mappings reported exactly as SPEC_REMOVED are removed
		// (never SPEC_MOVED, CASE_MISMATCH, or sparse-checkout hidden specs).
		rep, aErr := Analyze(ctx, runner, codeCtx, cfg, idxRes)
		if aErr != nil {
			return nil, aErr
		}
		for _, item := range rep.Specs {
			if item.Status == errs.StatusSpecRemoved {
				toRemoveSet[item.SpecPath] = struct{}{}
			}
		}
	}

	if len(opts.Specs) > 0 {
		mappingCands := make([]config.SpecCandidate, 0, len(cfg.Mappings))
		for _, m := range cfg.Mappings {
			mappingCands = append(mappingCands, config.SpecCandidate{
				SpecPath:   m.SpecPath,
				Kind:       m.Kind,
				SpecSHA256: m.SpecSHA256,
			})
		}
		for _, q := range opts.Specs {
			c, rErr := config.ResolveSpec(mappingCands, q, "")
			if rErr != nil {
				return nil, rErr
			}
			toRemoveSet[c.SpecPath] = struct{}{}
		}
	}

	removed := make([]string, 0, len(toRemoveSet))
	for p := range toRemoveSet {
		removed = append(removed, p)
	}
	sort.Strings(removed)

	if len(removed) == 0 {
		return &UnmarkResult{
			Removed:     []string{},
			Count:       0,
			ConfigDirty: isConfigDirty(ctx, runner, codeCtx.TopLevel),
			Warnings:    warnings,
		}, nil
	}

	for _, p := range removed {
		cfg.RemoveMappingByPath(p)
	}

	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return nil, err
	}

	staged := false
	committed := false
	configCommitSHA := ""
	if opts.CommitConfig {
		msg := fmt.Sprintf("chore(syspec): unmark %d specs", len(removed))
		if len(removed) == 1 {
			msg = "chore(syspec): unmark " + removed[0]
		}
		sha, didCommit, cErr := runner.CommitFile(ctx, codeCtx.TopLevel, config.ConfigFileName, msg)
		if cErr != nil {
			return nil, cErr
		}
		committed = didCommit
		configCommitSHA = sha
		staged = didCommit
	} else if opts.Stage {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr)
		}
		staged = true
	}

	return &UnmarkResult{
		Removed:         removed,
		Count:           len(removed),
		Staged:          staged,
		Committed:       committed,
		ConfigCommitSHA: configCommitSHA,
		ConfigDirty:     isConfigDirty(ctx, runner, codeCtx.TopLevel),
		Warnings:        warnings,
	}, nil
}

// MarkSpec binds a canonical specification to a reachable code commit in `.syspec.json`.
func MarkSpec(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts MarkOptions,
) (*MarkResult, error) {
	if err := security.ValidateSpecArg(opts.Spec); err != nil {
		return nil, err
	}
	batchRes, err := MarkSpecsBatch(ctx, runner, codeCtx, BatchMarkOptions{
		Specs:        []string{opts.Spec},
		Commit:       opts.Commit,
		Branch:       opts.Branch,
		Files:        opts.Files,
		FilesMode:    opts.FilesMode,
		Watch:        opts.Watch,
		SharedFiles:  opts.SharedFiles,
		Stage:        opts.Stage,
		CommitConfig: opts.CommitConfig,
		ForceUnlock:  opts.ForceUnlock,
	})
	if err != nil {
		return nil, err
	}
	res := batchRes.Results[0]
	res.Warnings = batchRes.Warnings
	return res, nil
}

// MarkSpecsBatch binds multiple canonical specifications (or all BUILDING specs on the current branch)
// to a reachable code commit in one atomic `.syspec.json` update.
func MarkSpecsBatch(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts BatchMarkOptions,
) (*BatchMarkResult, error) {
	autoBuilding := !opts.AllBuilding && len(opts.Specs) == 0
	for _, s := range opts.Specs {
		if err := security.ValidateSpecArg(s); err != nil {
			return nil, err
		}
	}
	explicitCommit := strings.TrimSpace(opts.Commit)
	commitArg := explicitCommit
	if commitArg == "" {
		commitArg = "HEAD"
	}
	if err := security.ValidateCommitArg(commitArg); err != nil {
		return nil, err
	}
	explicitBranch := strings.TrimSpace(opts.Branch)
	if explicitBranch != "" {
		if err := security.ValidateRefArg("--branch", explicitBranch); err != nil {
			return nil, err
		}
	}
	filesMode := strings.ToLower(strings.TrimSpace(opts.FilesMode))
	if filesMode == "" {
		filesMode = "merge"
	}
	if filesMode != "replace" && filesMode != "merge" {
		return nil, errs.New(errs.ErrInvalidArgument, "--files-mode must be 'replace' or 'merge'")
	}
	if codeCtx.UnbornHead {
		return nil, errs.New(errs.ErrUnbornHead, "cannot mark commit on a repository with unborn HEAD (no commits yet)")
	}

	var warnings []errs.Warning
	if codeCtx.DetachedHead {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnDetachedHead,
			Message: "HEAD is detached; marked commit is not yet anchored to a named branch",
		})
	}

	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "mark", opts.ForceUnlock, lock.DefaultTTL)
	if err != nil {
		return nil, err
	}
	defer fl.Release()
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale repository lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, err
	}

	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, false, opts.ForceUnlock)
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, idxRes.Warnings...)

	candidates := make([]config.SpecCandidate, 0, len(idxRes.Specs))
	for _, s := range idxRes.Specs {
		candidates = append(candidates, s.ToCandidate())
	}

	effectiveBranch := explicitBranch
	if effectiveBranch == "" && !codeCtx.DetachedHead && !codeCtx.UnbornHead {
		effectiveBranch = strings.TrimSpace(codeCtx.HeadBranch)
	}

	var targetQueries []string
	seenQuery := make(map[string]struct{})
	if opts.AllBuilding || autoBuilding {
		for _, m := range cfg.Mappings {
			if m.Status != config.MappingStatusBuilding || m.Building == nil {
				continue
			}
			if effectiveBranch != "" && m.Building.Branch != "" && m.Building.Branch != effectiveBranch {
				continue
			}
			if _, dup := seenQuery[m.SpecPath]; !dup {
				seenQuery[m.SpecPath] = struct{}{}
				targetQueries = append(targetQueries, m.SpecPath)
			}
		}
	}
	for _, q := range opts.Specs {
		if _, dup := seenQuery[q]; !dup {
			seenQuery[q] = struct{}{}
			targetQueries = append(targetQueries, q)
		}
	}
	if len(targetQueries) == 0 {
		if autoBuilding {
			msg := "no active BUILDING specifications found"
			if effectiveBranch != "" {
				msg += " on branch " + effectiveBranch
			}
			msg += "; pass a spec name (e.g. 'git syspec mark <spec>')"
			return nil, errs.New(errs.ErrInvalidArgument, msg)
		}
		msg := "no specifications in BUILDING status found"
		if effectiveBranch != "" {
			msg += " for branch " + effectiveBranch
		}
		return nil, errs.New(errs.ErrSpecNotFound, msg)
	}

	resolvedCands := make([]config.SpecCandidate, 0, len(targetQueries))
	seenSpec := make(map[string]struct{}, len(targetQueries))
	for _, q := range targetQueries {
		c, rErr := config.ResolveSpec(candidates, q, "")
		if rErr != nil {
			return nil, rErr
		}
		if _, dup := seenSpec[c.SpecPath]; !dup {
			seenSpec[c.SpecPath] = struct{}{}
			resolvedCands = append(resolvedCands, c)
		}
	}

	commitSHA, err := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, commitArg)
	if err != nil {
		return nil, errs.Wrap(errs.ErrInvalidArgument, "cannot resolve commit "+commitArg, err)
	}
	isAnc, ancErr := runner.IsAncestor(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, commitSHA, "HEAD")
	if ancErr != nil || !isAnc {
		if codeCtx.IsShallow {
			return nil, errs.New(errs.StatusShallowHistory, "cannot verify reachability of commit "+commitSHA+" in shallow repository")
		}
		return nil, errs.New(errs.StatusCommitOrphaned, "commit "+commitSHA+" is not reachable from HEAD")
	}

	touchedFiles, isMerge, err := runner.CommitTouchedFiles(ctx, codeCtx.TopLevel, commitSHA)
	if err != nil {
		return nil, err
	}
	// When commit defaults to HEAD (no explicit --commit), skip trailing `.syspec.json`-only
	// config commits (e.g. created by auto-commit on a preceding `start`/`mark`/`sync`)
	// so sequential `git syspec mark` calls bind to the actual code commit.
	if explicitCommit == "" && isOnlyConfigCommit(touchedFiles) {
		if codeSHA, codeFiles, codeMerge, found := findLatestCodeCommit(ctx, runner, codeCtx.TopLevel, commitSHA); found {
			commitSHA = codeSHA
			touchedFiles = codeFiles
			isMerge = codeMerge
		}
	}

	baseFiles := touchedFiles
	if len(opts.Files) > 0 {
		seenFiles := make(map[string]struct{})
		filtered := make([]string, 0)
		for _, f := range touchedFiles {
			if canon.MatchesAny(opts.Files, f) {
				if _, dup := seenFiles[f]; !dup {
					seenFiles[f] = struct{}{}
					filtered = append(filtered, f)
				}
			}
		}
		for _, pat := range opts.Files {
			if !strings.ContainsAny(pat, "*?[") {
				np, pErr := security.NormalizeSpecPath(codeCtx.TopLevel, pat)
				if pErr != nil {
					return nil, pErr
				}
				if _, dup := seenFiles[np]; !dup {
					seenFiles[np] = struct{}{}
					filtered = append(filtered, np)
				}
			}
		}
		sort.Strings(filtered)
		baseFiles = filtered
	}

	nowUTC := time.Now().UTC().Format(time.RFC3339)
	results := make([]*MarkResult, 0, len(resolvedCands))
	for _, specCand := range resolvedCands {
		prev := cfg.FindMappingByPath(specCand.SpecPath)
		trackedFiles := append([]string(nil), baseFiles...)
		if filesMode == "merge" && prev != nil && len(prev.Files) > 0 {
			mergedSet := make(map[string]struct{}, len(prev.Files)+len(trackedFiles))
			merged := make([]string, 0, len(prev.Files)+len(trackedFiles))
			for _, f := range trackedFiles {
				if _, dup := mergedSet[f]; !dup {
					mergedSet[f] = struct{}{}
					merged = append(merged, f)
				}
			}
			for _, oldFile := range prev.Files {
				if _, dup := mergedSet[oldFile]; dup {
					continue
				}
				if runner.PathExistsInTree(ctx, codeCtx.TopLevel, codeCtx.HeadSHA, oldFile) {
					mergedSet[oldFile] = struct{}{}
					merged = append(merged, oldFile)
				}
			}
			sort.Strings(merged)
			trackedFiles = merged
		}

		specBranch := effectiveBranch
		if specBranch == "" && prev != nil && prev.Building != nil {
			specBranch = strings.TrimSpace(prev.Building.Branch)
		}

		newMapping := config.Mapping{
			SpecPath:          specCand.SpecPath,
			Kind:              specCand.Kind,
			SpecSHA256:        specCand.SpecSHA256,
			SpecCommitSHA:     idxRes.ResolvedCommit,
			FilterFingerprint: cfg.Specs.Filters.Fingerprint(),
			CommitSHA:         commitSHA,
			Branch:            specBranch,
			MarkedAt:          nowUTC,
			Files:             trackedFiles,
			WatchedFiles:      opts.Watch,
			SharedFiles:       opts.SharedFiles,
			LFSPointer:        specCand.LFSPointer,
		}
		if prev != nil {
			if len(opts.SharedFiles) == 0 {
				newMapping.SharedFiles = prev.SharedFiles
			}
			if len(opts.Watch) == 0 {
				newMapping.WatchedFiles = prev.WatchedFiles
			}
			newMapping.History = append(newMapping.History, prev.History...)
			if prev.CommitSHA != "" && (prev.CommitSHA != commitSHA || prev.SpecSHA256 != specCand.SpecSHA256) {
				newMapping.History = append([]config.HistoryEntry{{
					SpecSHA256:    prev.SpecSHA256,
					SpecCommitSHA: prev.SpecCommitSHA,
					CommitSHA:     prev.CommitSHA,
					Branch:        prev.Branch,
					MarkedAt:      prev.MarkedAt,
				}}, newMapping.History...)
			}
		}

		cfg.UpsertMapping(newMapping)
		results = append(results, &MarkResult{
			SpecPath:     newMapping.SpecPath,
			SpecSHA256:   newMapping.SpecSHA256,
			CommitSHA:    newMapping.CommitSHA,
			Branch:       newMapping.Branch,
			MarkedAt:     newMapping.MarkedAt,
			MergeCommit:  isMerge,
			FilesMode:    filesMode,
			Files:        newMapping.Files,
			WatchedFiles: newMapping.WatchedFiles,
		})
	}

	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return nil, err
	}

	staged := false
	committed := false
	configCommitSHA := ""
	if opts.CommitConfig {
		msg := fmt.Sprintf("chore(syspec): mark %d specs aligned", len(results))
		if len(results) == 1 {
			msg = "chore(syspec): mark " + results[0].SpecPath + " aligned"
		}
		sha, didCommit, cErr := runner.CommitFile(ctx, codeCtx.TopLevel, config.ConfigFileName, msg)
		if cErr != nil {
			return nil, cErr
		}
		committed = didCommit
		configCommitSHA = sha
		staged = didCommit
	} else if opts.Stage {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr)
		}
		staged = true
	}

	dirty := isConfigDirty(ctx, runner, codeCtx.TopLevel)
	for _, r := range results {
		r.Staged = staged
		r.Committed = committed
		r.ConfigCommitSHA = configCommitSHA
		r.ConfigDirty = dirty
	}

	return &BatchMarkResult{
		Count:           len(results),
		CommitSHA:       commitSHA,
		Branch:          effectiveBranch,
		Results:         results,
		Staged:          staged,
		Committed:       committed,
		ConfigCommitSHA: configCommitSHA,
		ConfigDirty:     dirty,
		Warnings:        warnings,
	}, nil
}

// SyncOptions configures `SyncSpecs`.
type SyncOptions struct {
	Ref           string
	Stage         bool
	CommitConfig  bool
	Prune         bool
	AllowDiverged bool
	ForceUnlock   bool
}

// SyncResult is the structured output of `git syspec sync` and MCP `syspec_sync`.
type SyncResult struct {
	Mode            string           `json:"mode"`
	PinnedRef       string           `json:"pinnedRef,omitempty"`
	PreviousCommit  string           `json:"previousCommit,omitempty"`
	ResolvedCommit  string           `json:"resolvedCommit,omitempty"`
	Updated         bool             `json:"updated"`
	RefDiverged     bool             `json:"refDiverged"`
	Staged          bool             `json:"staged"`
	Committed       bool             `json:"committed,omitempty"`
	ConfigCommitSHA string           `json:"configCommitSha,omitempty"`
	ConfigDirty     bool             `json:"configDirty"`
	SpecsDirty      *gitx.DirtyState `json:"specsDirty,omitempty"`
	Pruned          *PruneResult     `json:"pruned,omitempty"`
	Warnings        []errs.Warning   `json:"-"`
}

// SyncSpecs fetches and advances `specs.resolvedCommit` in `.syspec.json` with optional prune/stage.
func SyncSpecs(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts SyncOptions,
) (*SyncResult, error) {
	newRef := strings.TrimSpace(opts.Ref)
	if newRef != "" {
		if err := security.ValidateRefArg("--ref", newRef); err != nil {
			return nil, err
		}
	}

	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "sync", opts.ForceUnlock, lock.DefaultTTL)
	if err != nil {
		return nil, err
	}
	defer fl.Release()

	var warnings []errs.Warning
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale repository lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, err
	}

	prevCommit := cfg.Specs.ResolvedCommit
	res := &SyncResult{
		Mode:           cfg.Specs.Mode,
		PinnedRef:      cfg.Specs.PinnedRef,
		PreviousCommit: prevCommit,
	}

	var specsRepoDir string
	if cfg.Specs.Mode == config.ModeRemote {
		targetRef := cfg.Specs.PinnedRef
		refChanged := false
		if newRef != "" && newRef != cfg.Specs.PinnedRef {
			targetRef = newRef
			refChanged = true
		}
		if targetRef == "" {
			targetRef = "main"
		}

		cacheDir, latestCommit, cacheWarns, cErr := specs.EnsureRemoteCache(ctx, runner, codeCtx.GitCommonDir, cfg.Specs.URL, targetRef, opts.ForceUnlock)
		warnings = append(warnings, cacheWarns...)
		if cErr != nil {
			return nil, cErr
		}
		specsRepoDir = cacheDir

		if !refChanged && prevCommit != "" && prevCommit != latestCommit {
			isAnc, ancErr := runner.IsAncestor(ctx, gitx.RunOptions{GitDir: cacheDir}, prevCommit, latestCommit)
			if ancErr == nil && !isAnc {
				res.RefDiverged = true
				if !opts.AllowDiverged {
					return nil, errs.New(errs.CodeRefDiverged, "upstream ref "+targetRef+" diverged (non-fast-forward) from "+prevCommit+" to "+latestCommit+"; inspect upstream history or re-run with --allow-diverged").
						WithDetails(map[string]any{
							"pinnedRef":      targetRef,
							"previousCommit": prevCommit,
							"upstreamLatest": latestCommit,
						})
				}
			}
		}

		cfg.Specs.PinnedRef = targetRef
		cfg.Specs.ResolvedCommit = latestCommit
		res.PinnedRef = targetRef
		res.ResolvedCommit = latestCommit
		res.Updated = refChanged || (prevCommit != latestCommit)
	} else {
		idxRes, eErr := specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
		if eErr != nil {
			return nil, eErr
		}
		warnings = append(warnings, idxRes.Warnings...)
		specsRepoDir = idxRes.SpecsRepoDir
		res.SpecsDirty = idxRes.SpecsDirty
		cfg.Specs.ResolvedCommit = idxRes.ResolvedCommit
		res.ResolvedCommit = idxRes.ResolvedCommit
		res.Updated = prevCommit != idxRes.ResolvedCommit
	}

	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return nil, err
	}

	if opts.CommitConfig {
		msg := "chore(syspec): sync specs"
		if res.PinnedRef != "" {
			msg = "chore(syspec): sync specs (" + res.PinnedRef + ")"
		}
		sha, didCommit, cErr := runner.CommitFile(ctx, codeCtx.TopLevel, config.ConfigFileName, msg)
		if cErr != nil {
			return nil, cErr
		}
		res.Committed = didCommit
		res.ConfigCommitSHA = sha
		res.Staged = didCommit
	} else if opts.Stage {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr)
		}
		res.Staged = true
	}

	res.ConfigDirty = isConfigDirty(ctx, runner, codeCtx.TopLevel)

	if opts.Prune {
		res.Pruned = PruneProposals(ctx, runner, codeCtx.GitDir, cfg.Specs.Mode, specsRepoDir, cfg.Specs.ResolvedCommit, PruneOptions{
			DryRun: false,
			All:    false,
		})
	}

	res.Warnings = warnings
	return res, nil
}

func isOnlyConfigCommit(files []string) bool {
	return len(files) == 1 && files[0] == config.ConfigFileName
}

func findLatestCodeCommit(ctx context.Context, runner *gitx.Runner, repoDir, startSHA string) (string, []string, bool, bool) {
	cur := startSHA
	for i := 0; i < 20; i++ {
		parent, err := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: repoDir}, cur+"^")
		if err != nil || parent == "" || parent == cur {
			return "", nil, false, false
		}
		files, isMerge, fErr := runner.CommitTouchedFiles(ctx, repoDir, parent)
		if fErr != nil {
			return "", nil, false, false
		}
		if !isOnlyConfigCommit(files) {
			return parent, files, isMerge, true
		}
		cur = parent
	}
	return "", nil, false, false
}
