package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
)

// App encapsulates CLI execution and I/O streams (fully testable in-process).
type App struct {
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	WorkDir string
	Runner  *gitx.Runner
}

// NewApp constructs an App with default gitx.Runner and provided streams.
func NewApp(stdout, stderr io.Writer, workDir string) *App {
	return &App{
		Stdin:   os.Stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		WorkDir: workDir,
		Runner:  gitx.NewRunner(),
	}
}

// Run dispatches the subcommand and returns the deterministic process exit code (0/1/2).
func (a *App) Run(ctx context.Context, args []string) int {
	jsonMode := HasJSONFlag(args)

	if len(args) == 0 {
		return a.runHelp(jsonMode)
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "help", "--help", "-h":
		if sub, ok := validSubcommandHelpArg(rest); ok {
			return a.runCommandHelp(sub, jsonMode)
		}
		return a.runHelp(jsonMode)
	case "version", "--version", "-v", "-V":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("version", jsonMode)
		}
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "version",
			OK:       true,
			ExitCode: errs.ExitOK,
			Data: map[string]any{
				"name":    "git-syspec",
				"version": Version,
				"license": "MIT",
			},
		})
	case "init":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("init", jsonMode)
		}
		return a.runInit(ctx, rest, jsonMode)
	case "drift", "status":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("drift", jsonMode)
		}
		return a.runDrift(ctx, rest, jsonMode)
	case "start":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("start", jsonMode)
		}
		return a.runStart(ctx, rest, jsonMode)
	case "mark":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("mark", jsonMode)
		}
		return a.runMark(ctx, rest, jsonMode)
	case "propose":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("propose", jsonMode)
		}
		return a.runPropose(ctx, rest, jsonMode)
	case "sync":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("sync", jsonMode)
		}
		return a.runSync(ctx, rest, jsonMode)
	case "prune":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("prune", jsonMode)
		}
		return a.runPrune(ctx, rest, jsonMode)
	case "show":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("show", jsonMode)
		}
		return a.runShow(ctx, rest, jsonMode)
	case "diff":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("diff", jsonMode)
		}
		return a.runDiff(ctx, rest, jsonMode)
	case "view":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("view", jsonMode)
		}
		return a.runView(ctx, rest, jsonMode)
	case "doctor":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("doctor", jsonMode)
		}
		return a.runDoctor(ctx, rest, jsonMode)
	case "completion":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("completion", jsonMode)
		}
		return a.runCompletion(rest, jsonMode)
	case "mcp":
		if HasHelpFlag(rest) {
			return a.runCommandHelp("mcp", jsonMode)
		}
		return a.runMCP(ctx, rest, jsonMode)
	default:
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  cmd,
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    errs.New(errs.ErrInvalidArgument, "unknown subcommand: "+cmd+" (expected init, drift, start, mark, propose, sync, prune, show, diff, view, doctor, completion, mcp, version, help)"),
		})
	}
}

func (a *App) runHelp(jsonMode bool) int {
	if jsonMode {
		return WriteResponse(a.Stdout, a.Stderr, true, Envelope{
			Command:  "help",
			OK:       true,
			ExitCode: errs.ExitOK,
			Data: map[string]any{
				"usage":    "git syspec <command> [flags]",
				"commands": sortedCommandNames(),
			},
		})
	}
	fmt.Fprintln(a.Stdout, `git-syspec (`+Version+`) - Sync Your Spec Git (MIT License)

Usage:
  git syspec <command> [flags]

Commands:
  init      Initialize .syspec.json and AGENTS.md (embedded '.specs' by default, or 'init <remote-url>')
  drift     Detect specification status (ALIGNED, UNKNOWN, BUILDING, SPEC_DRIFT), proposals, and anomalies
  start     Mark a specification as BUILDING (auto-commits .syspec.json; release with --cancel)
  mark      Bind specs (or active BUILDING specs with no args) to a code commit (auto-commits .syspec.json)
  propose   Prepare an isolated spec proposal ('propose <spec> [file]', piped stdin, optional --create-pr)
  sync      Fetch and advance specs resolvedCommit ('sync [ref]', auto-prunes merged proposals & commits config)
  prune     Remove merged or orphaned local proposal patches and syspec/* branches
  show      Display canonical specification content ('show <spec> [file]' or 'show <dir>/<file>')
  diff      Show unified diff for all drifted specs ('diff') or a single spec ('diff <spec>')
  view      Open local offline read-only Spec Viewer ('view [spec]' or 'view <remote-url> [dir]')
  doctor    Run non-destructive environment and repository health diagnostics
  completion Generate shell completion script (bash, zsh, fish, powershell)
  mcp       Run built-in Model Context Protocol (MCP) server over stdio JSON-RPC 2.0 ('mcp [repo-dir]')
  version   Print version information
  help      Show this help message (or 'git syspec help <command>')

Global Flags:
  --json             Emit strictly valid JSON to stdout (diagnostics on stderr)
  --timeout <sec>    Override Git network operation timeout in seconds
  --force-unlock     Force-recover a stale lock file

Exit Codes:
  0  Success (or no blocking drift)
  1  System, Git, configuration, argument, lock, or security error
  2  Blocking drift detected (when --fail-on-drift is set on drift)`)
	return errs.ExitOK
}

func (a *App) applyTimeoutFlag(pf *ParsedFlags) (*gitx.Runner, error) {
	sec, err := pf.ParseTimeoutSeconds()
	if err != nil {
		return nil, err
	}
	r := a.Runner
	if r == nil {
		r = gitx.NewRunner()
	}
	if sec > 0 {
		cp := *r
		cp.NetworkTimeout = time.Duration(sec) * time.Second
		return &cp, nil
	}
	return r, nil
}

func toAppError(err error) *errs.Error {
	if ae, ok := errs.As(err); ok {
		return ae
	}
	return errs.Wrap(errs.ErrInternal, err.Error(), err)
}
