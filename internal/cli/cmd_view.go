package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/viewer"
)

func (a *App) runView(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--spec"},
		{Name: "--port"},
		{Name: "--no-open", IsBool: true},
		{Name: "--fetch", IsBool: true},
		{Name: "--remote"},
		{Name: "--ref"},
		{Name: "--dir", Repeatable: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "view", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	remoteURL := strings.TrimSpace(pf.Strings["--remote"])
	dirs := SplitCommaOrRepeat(pf.Multi["--dir"])
	specArg := ""

	if len(pf.Positionals) >= 1 && IsRemoteURL(pf.Positionals[0]) {
		if remoteURL != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "view", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot specify both --remote and positional remote URL"),
			})
		}
		if strings.TrimSpace(pf.Strings["--spec"]) != "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "view", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "cannot combine positional remote URL with --spec"),
			})
		}
		remoteURL = strings.TrimSpace(pf.Positionals[0])
		if len(pf.Positionals) > 1 {
			dirs = append(dirs, pf.Positionals[1:]...)
		}
	} else {
		specArg, err = ResolveSingleSpecArg(pf.Strings["--spec"], pf.Positionals)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "view", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
			})
		}
	}

	port := 0
	if rawPort := strings.TrimSpace(pf.Strings["--port"]); rawPort != "" {
		p, pErr := strconv.Atoi(rawPort)
		if pErr != nil || p < 0 || p > 65535 {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "view", OK: false, ExitCode: errs.ExitError,
				Error: errs.New(errs.ErrInvalidArgument, "--port must be an integer between 0 and 65535"),
			})
		}
		port = p
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "view", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	srv, err := viewer.New(ctx, viewer.Options{
		WorkDir:     a.WorkDir,
		InitialSpec: specArg,
		Port:        port,
		Fetch:       pf.Bools["--fetch"],
		RemoteURL:   remoteURL,
		Ref:         strings.TrimSpace(pf.Strings["--ref"]),
		Dirs:        dirs,
		ForceUnlock: pf.Bools["--force-unlock"],
		Runner:      runner,
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "view", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	viewURL, shutdown, err := srv.Start(sigCtx)
	if err != nil {
		srv.Cleanup()
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "view", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	if !pf.Bools["--no-open"] {
		if openErr := viewer.OpenBrowser(viewURL); openErr != nil {
			fmt.Fprintf(a.Stderr, "warning: could not launch browser automatically (%v); open %s manually\n", openErr, viewURL)
		}
	}

	if jsonMode {
		WriteResponse(a.Stdout, a.Stderr, true, Envelope{
			Command:  "view",
			OK:       true,
			ExitCode: errs.ExitOK,
			Data: map[string]any{
				"url":        viewURL,
				"standalone": remoteURL != "",
			},
		})
	} else {
		fmt.Fprintf(a.Stdout, "git-syspec view: serving read-only spec viewer at %s\n", viewURL)
		fmt.Fprintf(a.Stdout, "  Press Ctrl+C to stop.\n")
	}

	<-sigCtx.Done()
	sdCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = shutdown(sdCtx)
	return errs.ExitOK
}
