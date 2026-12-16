package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func (a *App) runShow(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--file"},
		{Name: "--ref"},
		{Name: "--max-bytes"},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	specArg, err := ResolveSingleSpecArg(pf.Strings["--spec"], pf.Positionals)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	var maxBytes int64
	if raw := strings.TrimSpace(pf.Strings["--max-bytes"]); raw != "" {
		n, pErr := strconv.ParseInt(raw, 10, 64)
		if pErr != nil || n <= 0 {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "show", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "--max-bytes must be a positive integer"),
			})
		}
		maxBytes = n
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	res, err := specs.ShowSpec(ctx, runner, codeCtx, cfg, specs.ShowOptions{
		Spec:        specArg,
		File:        strings.TrimSpace(pf.Strings["--file"]),
		Ref:         strings.TrimSpace(pf.Strings["--ref"]),
		MaxBytes:    maxBytes,
		ForceUnlock: pf.Bools["--force-unlock"],
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "show",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: res.Warnings,
		Data:     res,
	})
}
