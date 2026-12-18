package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func (a *App) runDiff(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--fetch", IsBool: true},
		{Name: "--context"},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	specArg, err := ResolveSingleSpecArg(pf.Strings["--spec"], pf.Positionals)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	contextLines := 3
	if raw := strings.TrimSpace(pf.Strings["--context"]); raw != "" {
		n, pErr := strconv.Atoi(raw)
		if pErr != nil || n < 0 {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "diff", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "--context must be a non-negative integer"),
			})
		}
		contextLines = n
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	if strings.TrimSpace(specArg) == "" {
		res, dErr := specs.DiffAllDrifted(ctx, runner, codeCtx, cfg, specs.DiffOptions{
			Fetch:       pf.Bools["--fetch"],
			Context:     contextLines,
			ForceUnlock: pf.Bools["--force-unlock"],
		})
		if dErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(dErr),
			})
		}
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "diff",
			OK:       true,
			ExitCode: errs.ExitOK,
			Warnings: res.Warnings,
			Data:     res,
		})
	}

	res, err := specs.DiffSpec(ctx, runner, codeCtx, cfg, specs.DiffOptions{
		Spec:        specArg,
		Fetch:       pf.Bools["--fetch"],
		Context:     contextLines,
		ForceUnlock: pf.Bools["--force-unlock"],
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "diff", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "diff",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: res.Warnings,
		Data:     res,
	})
}
