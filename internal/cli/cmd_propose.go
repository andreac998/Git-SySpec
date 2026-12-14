package cli

import (
	"context"
	"path/filepath"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/propose"
)

func (a *App) runPropose(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--new", IsBool: true},
		{Name: "--content-file"},
		{Name: "--patch"},
		{Name: "--message"},
		{Name: "--title"},
		{Name: "--body"},
		{Name: "--base-sha"},
		{Name: "--push", IsBool: true},
		{Name: "--create-pr", IsBool: true},
		{Name: "--fetch", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 0 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[0]),
		})
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	forceUnlock := pf.Bools["--force-unlock"]
	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "propose", forceUnlock, lock.DefaultTTL)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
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
			Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	res, err := propose.Run(ctx, runner, codeCtx, cfg, propose.Options{
		SpecQuery:   pf.Strings["--spec"],
		NewSpec:     pf.Bools["--new"],
		ContentFile: pf.Strings["--content-file"],
		PatchFile:   pf.Strings["--patch"],
		Message:     pf.Strings["--message"],
		Title:       pf.Strings["--title"],
		Body:        pf.Strings["--body"],
		BaseSHA:     pf.Strings["--base-sha"],
		Push:        pf.Bools["--push"],
		CreatePR:    pf.Bools["--create-pr"],
		Fetch:       pf.Bools["--fetch"],
		ForceUnlock: forceUnlock,
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}
	warnings = append(warnings, res.Warnings...)

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "propose",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: warnings,
		Data:     res,
	})
}
