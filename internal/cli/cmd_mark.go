package cli

import (
	"context"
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

func (a *App) runMark(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--commit"},
		{Name: "--files", Repeatable: true},
		{Name: "--files-mode"},
		{Name: "--watch", Repeatable: true},
		{Name: "--shared-files", Repeatable: true},
		{Name: "--stage", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 0 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[0]),
		})
	}

	specQuery := pf.Strings["--spec"]
	commitArg := pf.Strings["--commit"]
	if err := security.ValidateSpecArg(specQuery); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if err := security.ValidateCommitArg(commitArg); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	filesMode := strings.ToLower(strings.TrimSpace(pf.Strings["--files-mode"]))
	if filesMode == "" {
		filesMode = "replace"
	}
	if filesMode != "replace" && filesMode != "merge" {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "--files-mode must be 'replace' or 'merge'"),
		})
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if codeCtx.UnbornHead {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrUnbornHead, "cannot mark commit on a repository with unborn HEAD (no commits yet)"),
		})
	}

	var warnings []errs.Warning
	if codeCtx.DetachedHead {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnDetachedHead,
			Message: "HEAD is detached; marked commit is not yet anchored to a named branch",
		})
	}

	// Acquire config lock before reading/updating .syspec.json
	forceUnlock := pf.Bools["--force-unlock"]
	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "mark", forceUnlock, lock.DefaultTTL)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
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
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	// Index current specs from configured provider
	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, false, forceUnlock)
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}
	warnings = append(warnings, idxRes.Warnings...)

	candidates := make([]config.SpecCandidate, 0, len(idxRes.Specs))
	for _, s := range idxRes.Specs {
		candidates = append(candidates, s.ToCandidate())
	}
	specCand, err := config.ResolveSpec(candidates, specQuery, "")
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	// Resolve and verify commit reachability in code repository
	commitSHA, err := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, commitArg)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
			Error: errs.Wrap(errs.ErrInvalidArgument, "cannot resolve commit "+commitArg, err),
		})
	}

	isAnc, ancErr := runner.IsAncestor(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, commitSHA, "HEAD")
	if ancErr != nil || !isAnc {
		if codeCtx.IsShallow {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.StatusShallowHistory, "cannot verify reachability of commit "+commitSHA+" in shallow repository"),
			})
		}
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
			Error: errs.New(errs.StatusCommitOrphaned, "commit "+commitSHA+" is not reachable from HEAD"),
		})
	}

	// Extract touched files (--first-parent for merge commits) and apply optional --files override
	touchedFiles, isMerge, err := runner.CommitTouchedFiles(ctx, codeCtx.TopLevel, commitSHA)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	trackedFiles := touchedFiles
	filesOverride := SplitCommaOrRepeat(pf.Multi["--files"])
	if len(filesOverride) > 0 {
		seenFiles := make(map[string]struct{})
		filtered := make([]string, 0)
		// First match globs against touchedFiles
		for _, f := range touchedFiles {
			if canon.MatchesAny(filesOverride, f) {
				if _, dup := seenFiles[f]; !dup {
					seenFiles[f] = struct{}{}
					filtered = append(filtered, f)
				}
			}
		}
		// If explicit literal paths (without wildcards) were provided, include them after bounds check
		for _, pat := range filesOverride {
			if !strings.ContainsAny(pat, "*?[") {
				np, pErr := security.NormalizeSpecPath(codeCtx.TopLevel, pat)
				if pErr != nil {
					return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
						Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(pErr),
					})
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

	// Build updated mapping preserving compact history, optional --files-mode merge, watchedFiles, and per-spec sharedFiles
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
			// Drop files that no longer exist in HEAD tree
			if runner.PathExistsInTree(ctx, codeCtx.TopLevel, codeCtx.HeadSHA, oldFile) {
				mergedSet[oldFile] = struct{}{}
				merged = append(merged, oldFile)
			}
		}
		sort.Strings(merged)
		trackedFiles = merged
	}

	nowUTC := time.Now().UTC().Format(time.RFC3339)
	perSpecShared := SplitCommaOrRepeat(pf.Multi["--shared-files"])
	watchedFiles := SplitCommaOrRepeat(pf.Multi["--watch"])
	newMapping := config.Mapping{
		SpecPath:          specCand.SpecPath,
		Kind:              specCand.Kind,
		SpecSHA256:        specCand.SpecSHA256,
		SpecCommitSHA:     idxRes.ResolvedCommit,
		FilterFingerprint: cfg.Specs.Filters.Fingerprint(),
		CommitSHA:         commitSHA,
		MarkedAt:          nowUTC,
		Files:             trackedFiles,
		WatchedFiles:      watchedFiles,
		SharedFiles:       perSpecShared,
		LFSPointer:        specCand.LFSPointer,
	}

	if prev != nil {
		if len(perSpecShared) == 0 {
			newMapping.SharedFiles = prev.SharedFiles
		}
		if len(watchedFiles) == 0 {
			newMapping.WatchedFiles = prev.WatchedFiles
		}
		newMapping.History = append(newMapping.History, prev.History...)
		if prev.CommitSHA != "" && (prev.CommitSHA != commitSHA || prev.SpecSHA256 != specCand.SpecSHA256) {
			newMapping.History = append([]config.HistoryEntry{{
				SpecSHA256:    prev.SpecSHA256,
				SpecCommitSHA: prev.SpecCommitSHA,
				CommitSHA:     prev.CommitSHA,
				MarkedAt:      prev.MarkedAt,
			}}, newMapping.History...)
		}
	}

	cfg.UpsertMapping(newMapping)
	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	staged := false
	if pf.Bools["--stage"] {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "mark", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr),
			})
		}
		staged = true
	}

	// Check whether .syspec.json has uncommitted changes so agent knows to commit it
	statusRes, _ := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"status", "--porcelain=v1"}, []string{config.ConfigFileName})
	configDirty := strings.TrimSpace(string(statusRes.Stdout)) != ""

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "mark",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: warnings,
		Data: map[string]any{
			"specPath":     newMapping.SpecPath,
			"specSha256":   newMapping.SpecSHA256,
			"commitSha":    newMapping.CommitSHA,
			"markedAt":     newMapping.MarkedAt,
			"mergeCommit":  isMerge,
			"filesMode":    filesMode,
			"files":        newMapping.Files,
			"watchedFiles": newMapping.WatchedFiles,
			"staged":       staged,
			"configDirty":  configDirty,
		},
	})
}
