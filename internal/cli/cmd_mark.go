package cli

import (
	"context"

	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func (a *App) runMark(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec", Repeatable: true},
		{Name: "--all-building", IsBool: true},
		{Name: "--commit"},
		{Name: "--branch"},
		{Name: "--files", Repeatable: true},
		{Name: "--files-mode"},
		{Name: "--watch", Repeatable: true},
		{Name: "--shared-files", Repeatable: true},
		{Name: "--stage", IsBool: true},
		{Name: "--no-commit", IsBool: true},
		{Name: "--commit-config", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	var specArgs []string
	specArgs = append(specArgs, pf.Multi["--spec"]...)
	specArgs = append(specArgs, pf.Positionals...)
	allBuilding := pf.Bools["--all-building"]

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

	commitConfig, stage, err := ResolveConfigCommitMode(pf.Bools["--commit-config"], pf.Bools["--stage"], pf.Bools["--no-commit"], codeCtx.UnbornHead)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	if allBuilding || len(specArgs) == 0 || len(specArgs) > 1 {
		res, mErr := drift.MarkSpecsBatch(ctx, runner, codeCtx, drift.BatchMarkOptions{
			Specs:        specArgs,
			AllBuilding:  allBuilding,
			Commit:       pf.Strings["--commit"],
			Branch:       pf.Strings["--branch"],
			Files:        SplitCommaOrRepeat(pf.Multi["--files"]),
			FilesMode:    pf.Strings["--files-mode"],
			Watch:        SplitCommaOrRepeat(pf.Multi["--watch"]),
			SharedFiles:  SplitCommaOrRepeat(pf.Multi["--shared-files"]),
			Stage:        stage,
			CommitConfig: commitConfig,
			ForceUnlock:  pf.Bools["--force-unlock"],
		})
		if mErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "mark", OK: false, ExitCode: errs.ExitError, Error: toAppError(mErr),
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

	singleSpec := specArgs[0]

	res, err := drift.MarkSpec(ctx, runner, codeCtx, drift.MarkOptions{
		Spec:         singleSpec,
		Commit:       pf.Strings["--commit"],
		Branch:       pf.Strings["--branch"],
		Files:        SplitCommaOrRepeat(pf.Multi["--files"]),
		FilesMode:    pf.Strings["--files-mode"],
		Watch:        SplitCommaOrRepeat(pf.Multi["--watch"]),
		SharedFiles:  SplitCommaOrRepeat(pf.Multi["--shared-files"]),
		Stage:        stage,
		CommitConfig: commitConfig,
		ForceUnlock:  pf.Bools["--force-unlock"],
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
