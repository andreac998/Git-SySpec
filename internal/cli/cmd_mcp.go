package cli

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/mcp"
)

func (a *App) runMCP(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--repo"},
		{Name: "--read-only", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mcp", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) > 1 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mcp", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[1]),
		})
	}
	repoDir := strings.TrimSpace(pf.Strings["--repo"])
	if len(pf.Positionals) == 1 {
		if repoDir != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "mcp", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --repo and positional repo directory"),
			})
		}
		repoDir = strings.TrimSpace(pf.Positionals[0])
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "mcp", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := mcp.NewServer(mcp.ServerOptions{
		RepoDir:  repoDir,
		WorkDir:  a.WorkDir,
		ReadOnly: pf.Bools["--read-only"],
		Version:  Version,
		Runner:   runner,
		Stdin:    os.Stdin,
		Stdout:   a.Stdout,
		Stderr:   a.Stderr,
	})
	if err := srv.Serve(sigCtx); err != nil {
		return errs.ExitError
	}
	return errs.ExitOK
}
