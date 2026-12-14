package cli

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

// SyncResult is the structured output of `git syspec sync`.
type SyncResult struct {
	Mode           string             `json:"mode"`
	PinnedRef      string             `json:"pinnedRef,omitempty"`
	PreviousCommit string             `json:"previousCommit,omitempty"`
	ResolvedCommit string             `json:"resolvedCommit,omitempty"`
	Updated        bool               `json:"updated"`
	RefDiverged    bool               `json:"refDiverged"`
	Staged         bool               `json:"staged"`
	ConfigDirty    bool               `json:"configDirty"`
	SpecsDirty     *gitx.DirtyState   `json:"specsDirty,omitempty"`
	Pruned         *drift.PruneResult `json:"pruned,omitempty"`
}

func (a *App) runSync(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--ref"},
		{Name: "--stage", IsBool: true},
		{Name: "--prune", IsBool: true},
		{Name: "--allow-diverged", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 0 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[0]),
		})
	}

	newRef := strings.TrimSpace(pf.Strings["--ref"])
	if newRef != "" {
		if err := security.ValidateRefArg("--ref", newRef); err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
			})
		}
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	forceUnlock := pf.Bools["--force-unlock"]
	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "sync", forceUnlock, lock.DefaultTTL)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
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
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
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

		cacheDir, latestCommit, cacheWarns, cErr := specs.EnsureRemoteCache(ctx, runner, codeCtx.GitCommonDir, cfg.Specs.URL, targetRef, forceUnlock)
		warnings = append(warnings, cacheWarns...)
		if cErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "sync", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(cErr),
			})
		}
		specsRepoDir = cacheDir

		// Guard against silent non-fast-forward rewrite (REF_DIVERGED) unless --allow-diverged or explicit --ref switch
		if !refChanged && prevCommit != "" && prevCommit != latestCommit {
			isAnc, ancErr := runner.IsAncestor(ctx, gitx.RunOptions{GitDir: cacheDir}, prevCommit, latestCommit)
			if ancErr == nil && !isAnc {
				res.RefDiverged = true
				if !pf.Bools["--allow-diverged"] {
					return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
						Command:  "sync",
						OK:       false,
						ExitCode: errs.ExitError,
						Warnings: warnings,
						Error: errs.New(errs.CodeRefDiverged, "upstream ref "+targetRef+" diverged (non-fast-forward) from "+prevCommit+" to "+latestCommit+"; inspect upstream history or re-run with --allow-diverged").
							WithDetails(map[string]any{
								"pinnedRef":      targetRef,
								"previousCommit": prevCommit,
								"upstreamLatest": latestCommit,
							}),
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
		// Embedded mode: update resolvedCommit to current HEAD of <specsDir>
		idxRes, eErr := specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
		if eErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "sync", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(eErr),
			})
		}
		warnings = append(warnings, idxRes.Warnings...)
		specsRepoDir = idxRes.SpecsRepoDir
		res.SpecsDirty = idxRes.SpecsDirty
		cfg.Specs.ResolvedCommit = idxRes.ResolvedCommit
		res.ResolvedCommit = idxRes.ResolvedCommit
		res.Updated = prevCommit != idxRes.ResolvedCommit
	}

	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	if pf.Bools["--stage"] {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "sync", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr),
			})
		}
		res.Staged = true
	}

	statusRes, _ := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"status", "--porcelain=v1"}, []string{config.ConfigFileName})
	res.ConfigDirty = strings.TrimSpace(string(statusRes.Stdout)) != ""

	if pf.Bools["--prune"] {
		res.Pruned = drift.PruneProposals(ctx, runner, codeCtx.GitDir, cfg.Specs.Mode, specsRepoDir, cfg.Specs.ResolvedCommit, drift.PruneOptions{
			DryRun: false,
			All:    false,
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "sync",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: warnings,
		Data:     res,
	})
}
