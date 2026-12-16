package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/propose"
)

func (a *App) runPropose(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--new", IsBool: true},
		{Name: "--stdin", IsBool: true},
		{Name: "--content-file"},
		{Name: "--patch"},
		{Name: "--repo", Repeatable: true},
		{Name: "--this-repo", IsBool: true},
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
	specArg, err := ResolveSingleSpecArg(pf.Strings["--spec"], pf.Positionals)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "propose", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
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

	contentFile := strings.TrimSpace(pf.Strings["--content-file"])
	readStdin := pf.Bools["--stdin"] || contentFile == "-"
	if contentFile == "-" {
		contentFile = ""
	}
	var inlineContent string
	if readStdin {
		if contentFile != "" || strings.TrimSpace(pf.Strings["--patch"]) != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "cannot combine --stdin with --content-file or --patch"),
			})
		}
		in := a.Stdin
		if in == nil {
			in = os.Stdin
		}
		raw, rErr := io.ReadAll(io.LimitReader(in, 4*1024*1024+1))
		if rErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.Wrap(errs.ErrInvalidArgument, "failed reading proposal content from stdin", rErr),
			})
		}
		if len(raw) == 0 {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "empty proposal content received on stdin"),
			})
		}
		if len(raw) > 4*1024*1024 {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "propose", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "stdin proposal content exceeds 4 MiB limit"),
			})
		}
		inlineContent = string(raw)
	}

	res, err := propose.Run(ctx, runner, codeCtx, cfg, propose.Options{
		SpecQuery:   specArg,
		NewSpec:     pf.Bools["--new"],
		Content:     inlineContent,
		ContentFile: contentFile,
		PatchFile:   pf.Strings["--patch"],
		TargetRepos: SplitCommaOrRepeat(pf.Multi["--repo"]),
		ThisRepo:    pf.Bools["--this-repo"],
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
