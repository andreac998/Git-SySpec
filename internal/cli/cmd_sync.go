package cli

import (
	"context"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

// SyncResult aliases drift.SyncResult for backward compatibility within package cli.
type SyncResult = drift.SyncResult

func (a *App) runSync(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--ref"},
		{Name: "--stage", IsBool: true},
		{Name: "--commit-config", IsBool: true},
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

	res, err := drift.SyncSpecs(ctx, runner, codeCtx, drift.SyncOptions{
		Ref:           pf.Strings["--ref"],
		Stage:         pf.Bools["--stage"],
		CommitConfig:  pf.Bools["--commit-config"],
		Prune:         pf.Bools["--prune"],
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
