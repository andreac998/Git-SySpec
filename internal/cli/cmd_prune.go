package cli

import (
	"context"
	"path/filepath"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func (a *App) runPrune(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--dry-run", IsBool: true},
		{Name: "--all", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "prune", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 0 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "prune", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[0]),
		})
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "prune", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "prune", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	forceUnlock := pf.Bools["--force-unlock"]
	dryRun := pf.Bools["--dry-run"]
	var warnings []errs.Warning

	if !dryRun {
		fl, lErr := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "prune", forceUnlock, lock.DefaultTTL)
		if lErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "prune", OK: false, ExitCode: errs.ExitError, Error: toAppError(lErr),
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
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "prune", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	var specsRepoDir string
	resolvedCommit := cfg.Specs.ResolvedCommit
	if cfg.Specs.Mode == config.ModeRemote {
		specsRepoDir = specs.RemoteCacheDir(codeCtx.GitCommonDir, cfg.Specs.URL)
		if !dryRun {
			cfl, cErr := lock.Acquire(specs.RemoteCacheLockPath(codeCtx.GitCommonDir), "prune-cache", forceUnlock, lock.DefaultTTL)
			if cErr != nil {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command: "prune", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(cErr),
				})
			}
			defer cfl.Release()
			if cfl.Recovered {
				warnings = append(warnings, errs.Warning{
					Code:    errs.WarnStaleLockRecovered,
					Message: "recovered stale shared remote cache lock",
					Details: map[string]any{"lockPath": cfl.Path},
				})
			}
		}
	} else {
		absDir, jErr := security.JoinWithinRoot(codeCtx.TopLevel, cfg.Specs.EmbeddedDir)
		if jErr == nil {
			specsRepoDir = absDir
			if sCtx, sErr := runner.ResolveRepoContext(ctx, absDir); sErr == nil && sCtx.HeadSHA != "" {
				resolvedCommit = sCtx.HeadSHA
			}
		}
	}

	res := drift.PruneProposals(ctx, runner, codeCtx.GitDir, cfg.Specs.Mode, specsRepoDir, resolvedCommit, drift.PruneOptions{
		DryRun: dryRun,
		All:    pf.Bools["--all"],
	})

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "prune",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: warnings,
		Data:     res,
	})
}
