package cli

import (
	"context"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func (a *App) runDrift(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--fetch", IsBool: true},
		{Name: "--fail-on-drift", IsBool: true},
		{Name: "--fail-on-unknown", IsBool: true},
		{Name: "--strict-heuristics", IsBool: true},
		{Name: "--status", Repeatable: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 0 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[0]),
		})
	}

	rawStatuses := SplitCommaOrRepeat(pf.Multi["--status"])
	statusFilter := make([]string, 0, len(rawStatuses))
	for _, rs := range rawStatuses {
		up := strings.ToUpper(strings.TrimSpace(rs))
		if !errs.IsValidDriftStatus(up) {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "drift", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "invalid --status value: "+rs),
			})
		}
		statusFilter = append(statusFilter, up)
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, pf.Bools["--fetch"], pf.Bools["--force-unlock"])
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	report, err := drift.Analyze(ctx, runner, codeCtx, cfg, idxRes, drift.AnalyzeOptions{
		StrictHeuristics: pf.Bools["--strict-heuristics"],
		FailOnUnknown:    pf.Bools["--fail-on-unknown"],
		StatusFilter:     statusFilter,
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "drift", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	exitCode := errs.ExitOK
	ok := true
	if pf.Bools["--fail-on-drift"] && report.HasBlockingDrift {
		exitCode = errs.ExitDrift
		ok = false
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "drift",
		OK:       ok,
		ExitCode: exitCode,
		Warnings: report.Warnings,
		Data:     report,
	})
}
