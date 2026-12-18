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
    drift|status) COMPREPLY=( $(compgen -W "--fetch --fail-on-drift --format --status --branch --all-repos --this-repo --fail-on-unknown --strict-heuristics --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    start)      COMPREPLY=( $(compgen -W "--note --cancel --force --no-commit --stage --assignee --branch --spec --commit-config --force-unlock --timeout --json --help" -- "${cur}") ) ;;
    mark)       COMPREPLY=( $(compgen -W "--commit --remove --remove-missing --no-commit --stage --watch --files --files-mode --branch --shared-files --spec --all-building --commit-config --force-unlock --timeout --json --help" -- "${cur}") ) ;;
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
    'status:Alias for drift'
    'start:Claim or release a specification in BUILDING status'
    'mark:Bind a specification to a code commit or remove obsolete mappings'
    'propose:Create an isolated spec proposal branch and patch'
    'sync:Advance resolvedCommit and prune merged proposals'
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
  case "$words[2]" in
    init)       _arguments '*:flag:(--dir --ref --agent-preset --mcp --all-repos --this-repo --template --mode --remote --embedded-dir --specs --base-branch --repo-scope --agent-file --shared-files --include --exclude --symlink-policy --repair --force-unlock --timeout --json --help)' ;;
    drift|status) _arguments '*:flag:(--fetch --fail-on-drift --format --status --branch --all-repos --this-repo --fail-on-unknown --strict-heuristics --force-unlock --timeout --json --help)' ;;
    start)      _arguments '*:flag:(--note --cancel --force --no-commit --stage --assignee --branch --spec --commit-config --force-unlock --timeout --json --help)' ;;
    mark)       _arguments '*:flag:(--commit --remove --remove-missing --no-commit --stage --watch --files --files-mode --branch --shared-files --spec --all-building --commit-config --force-unlock --timeout --json --help)' ;;
    propose)    _arguments '*:flag:(--new --create-pr --push --message --title --body --repo --all-repos --this-repo --base-sha --fetch --spec --content-file --patch --stdin --force-unlock --timeout --json --help)' ;;
    sync)       _arguments '*:flag:(--no-commit --stage --no-prune --allow-diverged --ref --prune --commit-config --force-unlock --timeout --json --help)' ;;
    prune)      _arguments '*:flag:(--dry-run --all --force-unlock --timeout --json --help)' ;;
    show)       _arguments '*:flag:(--spec --file --ref --max-bytes --force-unlock --timeout --json --help)' ;;
    diff)       _arguments '*:flag:(--spec --fetch --context --force-unlock --timeout --json --help)' ;;
    view)       _arguments '*:flag:(--spec --port --no-open --fetch --remote --ref --dir --force-unlock --timeout --json --help)' ;;
    doctor)     _arguments '*:flag:(--network --timeout --json --help)' ;;
    completion) _arguments '*:shell:(bash zsh fish powershell --json --help)' ;;
    mcp)        _arguments '*:flag:(--repo --read-only --timeout --help)' ;;
    *)          _arguments '*:flag:(--json --help --timeout --force-unlock)' ;;
  esac
}
compdef _git_syspec git-syspec
# commands: %s
`, cmds), nil
	case "fish":
		return `# fish completion for git-syspec
complete -c git-syspec -f
complete -c git-syspec -n '__fish_use_subcommand' -a 'init' -d 'Initialize or migrate .syspec.json'
complete -c git-syspec -n '__fish_use_subcommand' -a 'drift' -d 'Detect specification status and drift'
complete -c git-syspec -n '__fish_use_subcommand' -a 'status' -d 'Alias for drift'
complete -c git-syspec -n '__fish_use_subcommand' -a 'start' -d 'Mark specification BUILDING or cancel'
complete -c git-syspec -n '__fish_use_subcommand' -a 'mark' -d 'Bind specification to a commit or remove obsolete mappings'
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
complete -c git-syspec -n '__fish_seen_subcommand_from init' -l dir -d 'Specs directory'
complete -c git-syspec -n '__fish_seen_subcommand_from init' -l ref -d 'Pinned branch/tag/commit'
complete -c git-syspec -n '__fish_seen_subcommand_from init' -l agent-preset -d 'Agent preset(s)'
complete -c git-syspec -n '__fish_seen_subcommand_from init' -l mcp -d 'Scaffold MCP config'
complete -c git-syspec -n '__fish_seen_subcommand_from init' -l all-repos -d 'Show all repos in hub'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l fetch -d 'Fetch upstream specs'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l fail-on-drift -d 'Exit 2 on blocking drift'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l format -d 'Output format (human|json|markdown|github)'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l status -d 'Filter by drift status'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l branch -d 'Filter by branch'
complete -c git-syspec -n '__fish_seen_subcommand_from drift status' -l all-repos -d 'Show specs targeting other repos'
complete -c git-syspec -n '__fish_seen_subcommand_from start' -l note -d 'Work-in-progress note'
complete -c git-syspec -n '__fish_seen_subcommand_from start' -l cancel -d 'Release BUILDING lock'
complete -c git-syspec -n '__fish_seen_subcommand_from start' -l force -d 'Take over existing BUILDING lock'
complete -c git-syspec -n '__fish_seen_subcommand_from start' -l no-commit -d 'Do not auto-commit .syspec.json'
complete -c git-syspec -n '__fish_seen_subcommand_from start' -l stage -d 'Stage .syspec.json without committing'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l commit -d 'Code commit SHA or ref'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l remove -d 'Remove specified mapping(s)'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l remove-missing -d 'Remove all SPEC_REMOVED mappings'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l no-commit -d 'Do not auto-commit .syspec.json'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l stage -d 'Stage .syspec.json without committing'
complete -c git-syspec -n '__fish_seen_subcommand_from mark' -l watch -d 'Extra watched file globs'
complete -c git-syspec -n '__fish_seen_subcommand_from propose' -l new -d 'Propose new spec'
complete -c git-syspec -n '__fish_seen_subcommand_from propose' -l create-pr -d 'Push and open PR/MR'
complete -c git-syspec -n '__fish_seen_subcommand_from propose' -l push -d 'Push proposal branch'
complete -c git-syspec -n '__fish_seen_subcommand_from propose' -l message -d 'Proposal commit message'
complete -c git-syspec -n '__fish_seen_subcommand_from sync' -l no-commit -d 'Do not auto-commit .syspec.json'
complete -c git-syspec -n '__fish_seen_subcommand_from sync' -l stage -d 'Stage .syspec.json without committing'
complete -c git-syspec -n '__fish_seen_subcommand_from sync' -l no-prune -d 'Keep merged local proposals'
complete -c git-syspec -n '__fish_seen_subcommand_from sync' -l allow-diverged -d 'Accept non-fast-forward ref rewrite'
complete -c git-syspec -n '__fish_seen_subcommand_from prune' -l dry-run -d 'Preview removals'
complete -c git-syspec -n '__fish_seen_subcommand_from prune' -l all -d 'Remove all local proposals'
complete -c git-syspec -n '__fish_seen_subcommand_from show' -l ref -d 'Read spec from explicit ref'
complete -c git-syspec -n '__fish_seen_subcommand_from show' -l max-bytes -d 'Max content bytes'
complete -c git-syspec -n '__fish_seen_subcommand_from diff' -l fetch -d 'Diff against upstream latest'
complete -c git-syspec -n '__fish_seen_subcommand_from diff' -l context -d 'Unified diff context lines'
complete -c git-syspec -n '__fish_seen_subcommand_from view' -l port -d 'Local HTTP port'
complete -c git-syspec -n '__fish_seen_subcommand_from view' -l no-open -d 'Do not open browser'
complete -c git-syspec -n '__fish_seen_subcommand_from view' -l fetch -d 'Fetch upstream specs'
complete -c git-syspec -n '__fish_seen_subcommand_from doctor' -l network -d 'Probe remote specs connectivity'
complete -c git-syspec -n '__fish_seen_subcommand_from completion' -a 'bash zsh fish powershell'
complete -c git-syspec -n '__fish_seen_subcommand_from mcp' -l repo -d 'Target repository path'
complete -c git-syspec -n '__fish_seen_subcommand_from mcp' -l read-only -d 'Disable mutation tools'
complete -c git-syspec -l json -d 'Emit strictly valid JSON'
complete -c git-syspec -l help -s h -d 'Show help'
complete -c git-syspec -l timeout -d 'Git network timeout in seconds'
complete -c git-syspec -l force-unlock -d 'Recover stale lock file'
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
  $flags = @('--json', '--help', '--timeout', '--force-unlock', '--no-commit', '--no-prune', '--all-repos', '--this-repo', '--dir', '--ref', '--fetch', '--fail-on-drift', '--fail-on-unknown', '--format', '--status', '--branch', '--stage', '--remove', '--remove-missing', '--new', '--create-pr', '--push', '--message', '--note', '--cancel', '--commit', '--watch', '--port', '--no-open', '--agent-preset', '--mcp')
  $flags | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}
`, "'"+strings.Join(sortedCommandNames(), "', '")+"'"), nil
	default:
		return "", errs.New(errs.ErrInvalidArgument, "unsupported shell "+shell+" (expected bash, zsh, fish, or powershell)")
	}
}
