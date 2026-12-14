package cli

import (
	"context"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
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

	res, err := drift.MarkSpec(ctx, runner, codeCtx, drift.MarkOptions{
		Spec:        pf.Strings["--spec"],
		Commit:      pf.Strings["--commit"],
		Files:       SplitCommaOrRepeat(pf.Multi["--files"]),
		FilesMode:   pf.Strings["--files-mode"],
		Watch:       SplitCommaOrRepeat(pf.Multi["--watch"]),
		SharedFiles: SplitCommaOrRepeat(pf.Multi["--shared-files"]),
		Stage:       pf.Bools["--stage"],
		ForceUnlock: pf.Bools["--force-unlock"],
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "mark",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: res.Warnings,
		Data:     res,
	})
}
