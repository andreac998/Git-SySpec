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
	commitArg := strings.TrimSpace(opts.Commit)
	if commitArg == "" {
		commitArg = "HEAD"
	}
	if err := security.ValidateCommitArg(commitArg); err != nil {
		return nil, err
	}
	branch := strings.TrimSpace(opts.Branch)
	if branch != "" {
		if err := security.ValidateRefArg("--branch", branch); err != nil {
			return nil, err
		}
	}
	filesMode := strings.ToLower(strings.TrimSpace(opts.FilesMode))
	if filesMode == "" {
		filesMode = "replace"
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
	specCand, err := config.ResolveSpec(candidates, opts.Spec, "")
	if err != nil {
		return nil, err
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

	trackedFiles := touchedFiles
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
		trackedFiles = filtered
	}

	prev := cfg.FindMappingByPath(specCand.SpecPath)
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

	if branch == "" && !codeCtx.DetachedHead && !codeCtx.UnbornHead {
		branch = strings.TrimSpace(codeCtx.HeadBranch)
	}
	if branch == "" && prev != nil && prev.Building != nil {
		branch = strings.TrimSpace(prev.Building.Branch)
	}

	nowUTC := time.Now().UTC().Format(time.RFC3339)
	newMapping := config.Mapping{
		SpecPath:          specCand.SpecPath,
		Kind:              specCand.Kind,
		SpecSHA256:        specCand.SpecSHA256,
		SpecCommitSHA:     idxRes.ResolvedCommit,
		FilterFingerprint: cfg.Specs.Filters.Fingerprint(),
		CommitSHA:         commitSHA,
		Branch:            branch,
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
	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return nil, err
	}

	staged := false
	committed := false
	configCommitSHA := ""
	if opts.CommitConfig {
		sha, didCommit, cErr := runner.CommitFile(ctx, codeCtx.TopLevel, config.ConfigFileName, "chore(syspec): mark "+newMapping.SpecPath+" aligned")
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

	return &MarkResult{
		SpecPath:        newMapping.SpecPath,
		SpecSHA256:      newMapping.SpecSHA256,
		CommitSHA:       newMapping.CommitSHA,
		Branch:          newMapping.Branch,
		MarkedAt:        newMapping.MarkedAt,
		MergeCommit:     isMerge,
		FilesMode:       filesMode,
		Files:           newMapping.Files,
		WatchedFiles:    newMapping.WatchedFiles,
		Staged:          staged,
		Committed:       committed,
		ConfigCommitSHA: configCommitSHA,
		ConfigDirty:     isConfigDirty(ctx, runner, codeCtx.TopLevel),
		Warnings:        warnings,
	}, nil
}

// MarkSpecsBatch binds multiple canonical specifications (or all BUILDING specs on the current branch)
// to a reachable code commit in one atomic `.syspec.json` update.
func MarkSpecsBatch(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts BatchMarkOptions,
) (*BatchMarkResult, error) {
	if !opts.AllBuilding && len(opts.Specs) == 0 {
		return nil, errs.New(errs.ErrInvalidArgument, "provide at least one --spec/<spec> or pass --all-building")
	}
	for _, s := range opts.Specs {
		if err := security.ValidateSpecArg(s); err != nil {
			return nil, err
		}
	}
	commitArg := strings.TrimSpace(opts.Commit)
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
		filesMode = "replace"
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
	if opts.AllBuilding {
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
