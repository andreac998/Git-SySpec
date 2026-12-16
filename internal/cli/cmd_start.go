package cli

import (
	"context"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func (a *App) runStart(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--assignee"},
		{Name: "--branch"},
		{Name: "--note"},
		{Name: "--force", IsBool: true},
		{Name: "--cancel", IsBool: true},
		{Name: "--stage", IsBool: true},
		{Name: "--commit-config", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "start", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	specArg, err := ResolveSingleSpecArg(pf.Strings["--spec"], pf.Positionals)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "start", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "start", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "start", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	res, err := drift.StartSpec(ctx, runner, codeCtx, drift.StartOptions{
		Spec:         specArg,
		Assignee:     pf.Strings["--assignee"],
		Branch:       pf.Strings["--branch"],
		Note:         pf.Strings["--note"],
		Force:        pf.Bools["--force"],
		Cancel:       pf.Bools["--cancel"],
		Stage:        pf.Bools["--stage"],
		CommitConfig: pf.Bools["--commit-config"],
		ForceUnlock:  pf.Bools["--force-unlock"],
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "start", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "start",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: res.Warnings,
		Data:     res,
	})
}
