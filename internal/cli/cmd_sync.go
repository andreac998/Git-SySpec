package cli

import (
	"context"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

// SyncResult aliases drift.SyncResult for backward compatibility within package cli.
type SyncResult = drift.SyncResult

func (a *App) runSync(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--ref"},
		{Name: "--stage", IsBool: true},
		{Name: "--no-commit", IsBool: true},
		{Name: "--commit-config", IsBool: true},
		{Name: "--prune", IsBool: true},
		{Name: "--no-prune", IsBool: true},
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
	if len(pf.Positionals) > 1 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[1]),
		})
	}
	refArg := strings.TrimSpace(pf.Strings["--ref"])
	if len(pf.Positionals) == 1 {
		if refArg != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "sync", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --ref and positional ref argument"),
			})
		}
		refArg = strings.TrimSpace(pf.Positionals[0])
	}
	if pf.Bools["--prune"] && pf.Bools["--no-prune"] {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "cannot combine --prune and --no-prune"),
		})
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

	commitConfig, stage, err := ResolveConfigCommitMode(pf.Bools["--commit-config"], pf.Bools["--stage"], pf.Bools["--no-commit"], codeCtx.UnbornHead)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	res, err := drift.SyncSpecs(ctx, runner, codeCtx, drift.SyncOptions{
		Ref:           refArg,
		Stage:         stage,
		CommitConfig:  commitConfig,
		Prune:         !pf.Bools["--no-prune"],
		AllowDiverged: pf.Bools["--allow-diverged"],
		ForceUnlock:   pf.Bools["--force-unlock"],
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "sync", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "sync",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: res.Warnings,
		Data:     res,
	})
}
