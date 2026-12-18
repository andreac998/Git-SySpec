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
	specArg := strings.TrimSpace(pf.Strings["--spec"])
	fileArg := strings.TrimSpace(pf.Strings["--file"])
	switch len(pf.Positionals) {
	case 0:
	case 1:
		if specArg != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "show", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --spec and positional spec argument"),
			})
		}
		specArg = pf.Positionals[0]
	case 2:
		if specArg != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "show", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --spec and positional spec argument"),
			})
		}
		if fileArg != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "show", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --file and positional file argument"),
			})
		}
		specArg = pf.Positionals[0]
		fileArg = strings.TrimSpace(pf.Positionals[1])
	default:
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "show", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[2]),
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
		File:        fileArg,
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
