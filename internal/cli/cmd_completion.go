package cli

import (
	"fmt"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// CompletionResult is the structured JSON payload of `git syspec completion`.
type CompletionResult struct {
	Shell  string `json:"shell"`
	Script string `json:"script"`
}

func (a *App) runCompletion(args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "completion", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}
	if len(pf.Positionals) != 1 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "completion", OK: false, ExitCode: errs.ExitError,
			Error: errs.New(errs.ErrInvalidArgument, "usage: git syspec completion <bash|zsh|fish|powershell>"),
		})
	}

	shell := strings.ToLower(strings.TrimSpace(pf.Positionals[0]))
	script, err := buildCompletionScript(shell)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "completion", OK: false, ExitCode: errs.ExitError, Error: toAppError(err),
		})
	}

	if jsonMode {
		return WriteResponse(a.Stdout, a.Stderr, true, Envelope{
			Command:  "completion",
			OK:       true,
			ExitCode: errs.ExitOK,
			Data:     CompletionResult{Shell: shell, Script: script},
		})
	}
	fmt.Fprint(a.Stdout, script)
	return errs.ExitOK
}

func buildCompletionScript(shell string) (string, error) {
	cmds := strings.Join(sortedCommandNames(), " ")
	switch shell {
	case "bash":
		return fmt.Sprintf(`# bash completion for git-syspec
_git_syspec_complete() {
  local cur prev commands
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  commands="%s"
  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "${commands}" -- "${cur}") )
    return 0
  fi
  case "${COMP_WORDS[1]}" in
    init)       COMPREPLY=( $(compgen -W "--dir --ref --agent-preset --mcp --all-repos --template --mode --remote --embedded-dir --specs --base-branch --repo-scope --this-repo --agent-file --shared-files --include --exclude --symlink-policy --repair --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    drift)      COMPREPLY=( $(compgen -W "--fetch --fail-on-drift --format --status --branch --all-repos --this-repo --fail-on-unknown --strict-heuristics --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    start)      COMPREPLY=( $(compgen -W "--note --cancel --force --no-commit --stage --assignee --branch --spec --commit-config --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    mark)       COMPREPLY=( $(compgen -W "--commit --no-commit --stage --watch --files --files-mode --branch --shared-files --spec --all-building --commit-config --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    propose)    COMPREPLY=( $(compgen -W "--new --create-pr --push --message --title --body --repo --all-repos --this-repo --base-sha --fetch --spec --content-file --patch --stdin --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    sync)       COMPREPLY=( $(compgen -W "--no-commit --stage --no-prune --allow-diverged --ref --prune --commit-config --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    prune)      COMPREPLY=( $(compgen -W "--dry-run --all --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    show)       COMPREPLY=( $(compgen -W "--spec --file --ref --max-bytes --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    diff)       COMPREPLY=( $(compgen -W "--spec --fetch --context --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    view)       COMPREPLY=( $(compgen -W "--spec --port --no-open --fetch --remote --ref --dir --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    doctor)     COMPREPLY=( $(compgen -W "--network --timeout --json --help" -- "${cur}") ) ;;
    completion) COMPREPLY=( $(compgen -W "bash zsh fish powershell --json --help" -- "${cur}") ) ;;
    mcp)        COMPREPLY=( $(compgen -W "--repo --read-only --timeout --help" -- "${cur}") ) ;;
  esac
}
complete -F _git_syspec_complete git-syspec
`, cmds), nil
	case "zsh":
		return fmt.Sprintf(`#compdef git-syspec
_git_syspec() {
  local -a commands
  commands=(
    'init:Initialize or migrate .syspec.json and agent instructions'
    'drift:Detect specification status, open proposals, and anomalies'
    'start:Claim or release a specification in BUILDING status'
    'mark:Bind a specification to a code commit'
    'propose:Create an isolated spec proposal branch and patch'
    'sync:Advance resolvedCommit and optionally prune merged proposals'
    'prune:Remove merged or orphaned local proposals'
    'show:Display specification content or directory manifest zero-checkout'
    'diff:Show unified diff between marked and current specification'
    'view:Open local offline read-only Spec Viewer in browser'
    'doctor:Run environment and repository health diagnostics'
    'completion:Generate shell completion scripts'
    'mcp:Run built-in MCP server over stdio JSON-RPC 2.0'
    'version:Print version information'
    'help:Show help for git-syspec or a subcommand'
  )
  if (( CURRENT == 2 )); then
    _describe 'command' commands
    return
  fi
  _arguments '*:flag:(--json --help --timeout --force-unlock)'
}
compdef _git_syspec git-syspec
# commands: %s
`, cmds), nil
	case "fish":
		return `# fish completion for git-syspec
complete -c git-syspec -f
complete -c git-syspec -n '__fish_use_subcommand' -a 'init' -d 'Initialize or migrate .syspec.json'
complete -c git-syspec -n '__fish_use_subcommand' -a 'drift' -d 'Detect specification status and drift'
complete -c git-syspec -n '__fish_use_subcommand' -a 'start' -d 'Mark specification BUILDING or cancel'
complete -c git-syspec -n '__fish_use_subcommand' -a 'mark' -d 'Bind specification to a commit'
complete -c git-syspec -n '__fish_use_subcommand' -a 'propose' -d 'Prepare a spec update proposal'
complete -c git-syspec -n '__fish_use_subcommand' -a 'sync' -d 'Advance pinned spec commit'
complete -c git-syspec -n '__fish_use_subcommand' -a 'prune' -d 'Remove merged local proposals'
complete -c git-syspec -n '__fish_use_subcommand' -a 'show' -d 'Show specification content zero-checkout'
complete -c git-syspec -n '__fish_use_subcommand' -a 'diff' -d 'Diff marked vs current specification'
complete -c git-syspec -n '__fish_use_subcommand' -a 'view' -d 'Open local read-only Spec Viewer'
complete -c git-syspec -n '__fish_use_subcommand' -a 'doctor' -d 'Run repository health checks'
complete -c git-syspec -n '__fish_use_subcommand' -a 'completion' -d 'Generate shell completions'
complete -c git-syspec -n '__fish_use_subcommand' -a 'mcp' -d 'Run built-in MCP stdio server'
complete -c git-syspec -n '__fish_use_subcommand' -a 'version' -d 'Print version info'
complete -c git-syspec -n '__fish_use_subcommand' -a 'help' -d 'Show help'
complete -c git-syspec -l json -d 'Emit strictly valid JSON'
complete -c git-syspec -l help -s h -d 'Show help'
`, nil
	case "powershell":
		return fmt.Sprintf(`# PowerShell completion for git-syspec
Register-ArgumentCompleter -Native -CommandName git-syspec -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $tokens = $commandAst.CommandElements | ForEach-Object { $_.Value }
  $commands = @(%s)
  if ($tokens.Count -le 2) {
    $commands | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
    return
  }
  $flags = @('--json', '--help', '--timeout', '--force-unlock', '--no-commit', '--no-prune', '--all-repos', '--this-repo', '--dir', '--ref', '--fetch', '--fail-on-drift', '--fail-on-unknown', '--format', '--status', '--branch', '--stage', '--new', '--create-pr', '--push', '--message', '--note', '--cancel', '--commit', '--watch', '--port', '--no-open', '--agent-preset', '--mcp')
  $flags | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}
`, "'"+strings.Join(sortedCommandNames(), "', '")+"'"), nil
	default:
		return "", errs.New(errs.ErrInvalidArgument, "unsupported shell "+shell+" (expected bash, zsh, fish, or powershell)")
	}
}
