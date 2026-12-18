package cli

import (
	"fmt"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// FlagHelp documents one CLI option in structured `--help` / `--json` output.
type FlagHelp struct {
	Name        string `json:"name"`
	Type        string `json:"type"`            // "bool", "string", "int", "string[]"
	Group       string `json:"group,omitempty"` // "", "advanced", "global"
	Description string `json:"description"`
}

// CommandHelp describes a subcommand for `git syspec <cmd> --help` and `git syspec help <cmd>`.
type CommandHelp struct {
	Command  string     `json:"command"`
	Summary  string     `json:"summary"`
	Usage    string     `json:"usage"`
	Examples []string   `json:"examples,omitempty"`
	Flags    []FlagHelp `json:"flags"`
}

// HasHelpFlag reports whether args contain `--help` or `-h` before `--`.
func HasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

var commandHelpCatalog = map[string]CommandHelp{
	"init": {
		Command: "init",
		Summary: "Initialize or migrate .syspec.json, specs-repo (embedded by default, or remote URL), and agent files",
		Usage:   "git syspec init [<remote-url> | <embedded-dir>] [options]",
		Examples: []string{
			"git syspec init",
			"git syspec init https://github.com/org/specs-repo.git",
			"git syspec init https://github.com/org/specs-repo.git --dir specs",
			"git syspec init --agent-preset auto --mcp",
		},
		Flags: []FlagHelp{
			{Name: "--dir", Type: "string[]", Description: "Directory to track without glob syntax (repeatable, e.g. --dir specs)"},
			{Name: "--ref", Type: "string", Description: "Pinned branch, tag, or commit in remote specs-repo (auto-detected if omitted)"},
			{Name: "--agent-preset", Type: "string[]", Description: "Agent rules + SKILL.md presets: aaif, antigravity (agy), pi, omp, vscode, claude, copilot, cursor, windsurf, auto, all"},
			{Name: "--mcp", Type: "bool", Description: "Non-destructively scaffold/merge git-syspec into project MCP JSON config"},
			{Name: "--all-repos", Type: "bool", Description: "Track all repos in a 1:N hub (fresh remote init defaults to this-repo)"},
			{Name: "--template", Type: "string", Description: "Initial template for new AGENTS.md: none or standard"},

			{Name: "--mode", Type: "string", Group: "advanced", Description: "Explicit specs repository mode: remote or embedded (usually inferred)"},
			{Name: "--remote", Type: "string", Group: "advanced", Description: "Remote specs repository URL (alias for positional <remote-url>)"},
			{Name: "--embedded-dir", Type: "string", Group: "advanced", Description: "Local directory for embedded specs repo (default: .specs)"},
			{Name: "--specs", Type: "string[]", Group: "advanced", Description: "Explicit spec root files, directories (trailing '/'), or globs"},
			{Name: "--base-branch", Type: "string", Group: "advanced", Description: "Code repo base branch for UNMERGED_COMMIT signals (auto-detected)"},
			{Name: "--repo-scope", Type: "string", Group: "advanced", Description: "1:N repository scope filter: this-repo or all"},
			{Name: "--this-repo", Type: "bool", Group: "advanced", Description: "Shorthand for --repo-scope this-repo"},
			{Name: "--agent-file", Type: "string", Group: "advanced", Description: "Primary agent instructions file path (default: AGENTS.md)"},
			{Name: "--shared-files", Type: "string[]", Group: "advanced", Description: "Glob patterns ignored by CODE_SHIFTED (supports !negation)"},
			{Name: "--include", Type: "string[]", Group: "advanced", Description: "Include filter globs for specs indexing"},
			{Name: "--exclude", Type: "string[]", Group: "advanced", Description: "Exclude filter globs for specs indexing"},
			{Name: "--symlink-policy", Type: "string", Group: "advanced", Description: "Symlink policy: exclude or hash-target"},
			{Name: "--repair", Type: "bool", Group: "advanced", Description: "Repair malformed .syspec.json from defaults"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale repository or cache lock"},
		},
	},
	"drift": {
		Command: "drift",
		Summary: "Detect specification status (ALIGNED, UNKNOWN, BUILDING, SPEC_DRIFT), open proposals, and anomalies",
		Usage:   "git syspec drift [<spec>...] [options]",
		Examples: []string{
			"git syspec drift",
			"git syspec drift auth",
			"git syspec drift --fetch --fail-on-drift",
			"git syspec drift --format markdown",
		},
		Flags: []FlagHelp{
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache to detect upstream updates without mutating resolvedCommit"},
			{Name: "--fail-on-drift", Type: "bool", Description: "Exit with code 2 when blocking drift is detected (for CI / hooks)"},
			{Name: "--format", Type: "string", Description: "Output format: human (default), json, markdown, or github"},
			{Name: "--status", Type: "string[]", Description: "Filter displayed specs by status (CSV or repeatable, e.g. UNKNOWN,BUILDING)"},
			{Name: "--branch", Type: "string", Description: "Filter displayed specs by implementation or building branch"},

			{Name: "--all-repos", Type: "bool", Group: "advanced", Description: "Include specs targeting other repositories even when repoScope=this-repo"},
			{Name: "--this-repo", Type: "bool", Group: "advanced", Description: "Skip unmapped specs whose YAML frontmatter targets only other repositories"},
			{Name: "--fail-on-unknown", Type: "bool", Group: "advanced", Description: "Treat UNKNOWN specs as blocking when combined with --fail-on-drift"},
			{Name: "--strict-heuristics", Type: "bool", Group: "advanced", Description: "Treat CODE_SHIFTED and REVERTED_COMMIT as blocking drift"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout (alias for --format json)"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"start": {
		Command: "start",
		Summary: "Claim a specification as BUILDING (auto-commits .syspec.json) or release with --cancel",
		Usage:   "git syspec start <spec> [options]",
		Examples: []string{
			"git syspec start greeting",
			"git syspec start auth --note \"Implementing OAuth2\"",
			"git syspec start greeting --cancel",
		},
		Flags: []FlagHelp{
			{Name: "--note", Type: "string", Description: "Optional short progress note"},
			{Name: "--cancel", Type: "bool", Description: "Clear BUILDING status and restore previous state"},
			{Name: "--force", Type: "bool", Description: "Reassign a spec already in BUILDING status by another assignee"},
			{Name: "--no-commit", Type: "bool", Description: "Save .syspec.json without creating a commit"},
			{Name: "--stage", Type: "bool", Description: "Stage .syspec.json without committing"},

			{Name: "--assignee", Type: "string", Group: "advanced", Description: "Override team member name (default: git config user.name/email)"},
			{Name: "--branch", Type: "string", Group: "advanced", Description: "Override working branch name (default: current Git branch)"},
			{Name: "--spec", Type: "string", Group: "advanced", Description: "Legacy alias for positional <spec>"},
			{Name: "--commit-config", Type: "bool", Group: "advanced", Description: "Legacy alias (auto-commit is now enabled by default)"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"mark": {
		Command: "mark",
		Summary: "Bind specs (or active BUILDING specs when omitted) to a code commit and auto-commit .syspec.json",
		Usage:   "git syspec mark [<spec>...] [options]",
		Examples: []string{
			"git syspec mark",
			"git syspec mark greeting",
			"git syspec mark auth billing",
			"git syspec mark --remove-missing",
		},
		Flags: []FlagHelp{
			{Name: "--commit", Type: "string", Description: "Code commit SHA or ref reachable from HEAD (default: latest code commit)"},
			{Name: "--remove", Type: "bool", Description: "Remove the specified mapping(s) from .syspec.json"},
			{Name: "--remove-missing", Type: "bool", Description: "Remove all mappings whose specs no longer exist (SPEC_REMOVED)"},
			{Name: "--no-commit", Type: "bool", Description: "Save .syspec.json without creating a commit"},
			{Name: "--stage", Type: "bool", Description: "Stage .syspec.json without committing"},
			{Name: "--watch", Type: "string[]", Description: "Per-spec glob patterns monitored for CODE_SHIFTED"},

			{Name: "--files", Type: "string[]", Group: "advanced", Description: "Override or filter mapped code files"},
			{Name: "--files-mode", Type: "string", Group: "advanced", Description: "How to update mapped files: merge (default) or replace"},
			{Name: "--branch", Type: "string", Group: "advanced", Description: "Override implementation branch name (default: current Git branch)"},
			{Name: "--shared-files", Type: "string[]", Group: "advanced", Description: "Per-spec shared file ignore patterns (supports !negation)"},
			{Name: "--spec", Type: "string[]", Group: "advanced", Description: "Legacy alias for positional <spec>..."},
			{Name: "--all-building", Type: "bool", Group: "advanced", Description: "Legacy alias (omitting <spec> marks active BUILDING specs automatically)"},
			{Name: "--commit-config", Type: "bool", Group: "advanced", Description: "Legacy alias (auto-commit is now enabled by default)"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"propose": {
		Command: "propose",
		Summary: "Prepare an isolated spec proposal (branch + patch, piped stdin or local file, optional --create-pr)",
		Usage:   "git syspec propose <spec> [<file>] [options]",
		Examples: []string{
			"git syspec propose auth draft.md",
			"git syspec propose auth draft.md --create-pr",
			"cat new-spec.md | git syspec propose specs/payments.md --new",
		},
		Flags: []FlagHelp{
			{Name: "--new", Type: "bool", Description: "Propose a brand new specification file"},
			{Name: "--create-pr", Type: "bool", Description: "Push branch and create/update a PR/MR via gh or glab"},
			{Name: "--push", Type: "bool", Description: "Push the proposal branch without opening a PR/MR"},
			{Name: "--message", Type: "string", Description: "Commit message for the proposal commit"},
			{Name: "--title", Type: "string", Description: "Pull/Merge Request title"},

			{Name: "--body", Type: "string", Group: "advanced", Description: "Pull/Merge Request description"},
			{Name: "--repo", Type: "string[]", Group: "advanced", Description: "Canonical target repo URL injected into YAML frontmatter on --new"},
			{Name: "--all-repos", Type: "bool", Group: "advanced", Description: "Skip automatic this-repo frontmatter injection on --new"},
			{Name: "--this-repo", Type: "bool", Group: "advanced", Description: "Explicitly inject current repo origin URL into frontmatter on --new"},
			{Name: "--base-sha", Type: "string", Group: "advanced", Description: "Expected base spec SHA-256 guard"},
			{Name: "--fetch", Type: "bool", Group: "advanced", Description: "Fetch upstream before verifying UPSTREAM_SPEC_CHANGED"},
			{Name: "--spec", Type: "string", Group: "advanced", Description: "Legacy alias for positional <spec>"},
			{Name: "--content-file", Type: "string", Group: "advanced", Description: "Legacy alias for positional <file> (use '-' for stdin)"},
			{Name: "--patch", Type: "string", Group: "advanced", Description: "Unified patch file (auto-detected for .patch/.diff positional files)"},
			{Name: "--stdin", Type: "bool", Group: "advanced", Description: "Explicitly require reading content from stdin (auto-detected when piped)"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"sync": {
		Command: "sync",
		Summary: "Fetch and advance specs resolvedCommit, prune merged proposals, and auto-commit .syspec.json",
		Usage:   "git syspec sync [<ref>] [options]",
		Examples: []string{
			"git syspec sync",
			"git syspec sync v2.0",
			"git syspec sync --no-commit",
		},
		Flags: []FlagHelp{
			{Name: "--no-commit", Type: "bool", Description: "Save .syspec.json without creating a commit"},
			{Name: "--stage", Type: "bool", Description: "Stage .syspec.json without committing"},
			{Name: "--no-prune", Type: "bool", Description: "Keep merged local proposal patches and syspec/* branches"},
			{Name: "--allow-diverged", Type: "bool", Description: "Accept non-fast-forward upstream history rewrite (REF_DIVERGED)"},

			{Name: "--ref", Type: "string", Group: "advanced", Description: "Legacy alias for positional <ref>"},
			{Name: "--prune", Type: "bool", Group: "advanced", Description: "Legacy alias (merged proposals are now pruned by default)"},
			{Name: "--commit-config", Type: "bool", Group: "advanced", Description: "Legacy alias (auto-commit is now enabled by default)"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"prune": {
		Command: "prune",
		Summary: "Remove merged or orphaned local proposal patches and syspec/* branches",
		Usage:   "git syspec prune [options]",
		Examples: []string{
			"git syspec prune",
			"git syspec prune --dry-run",
			"git syspec prune --all",
		},
		Flags: []FlagHelp{
			{Name: "--dry-run", Type: "bool", Description: "Preview proposals that would be removed without deleting them"},
			{Name: "--all", Type: "bool", Description: "Remove all local proposal artifacts regardless of merge status"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"show": {
		Command: "show",
		Summary: "Display canonical specification content or directory manifest zero-checkout",
		Usage:   "git syspec show <spec> [<file>] [options]",
		Examples: []string{
			"git syspec show auth",
			"git syspec show specs/api/openapi.yaml",
			"git syspec show api openapi.yaml",
		},
		Flags: []FlagHelp{
			{Name: "--ref", Type: "string", Description: "Read specification from an explicit commit or ref in specs-repo"},
			{Name: "--max-bytes", Type: "int", Description: "Maximum content bytes to return (default: 1048576)"},

			{Name: "--spec", Type: "string", Group: "advanced", Description: "Legacy alias for positional <spec>"},
			{Name: "--file", Type: "string", Group: "advanced", Description: "Legacy alias for positional <file> inside a directory specification"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"diff": {
		Command: "diff",
		Summary: "Show unified diff for all drifted specs (no args) or a specific specification",
		Usage:   "git syspec diff [<spec>] [options]",
		Examples: []string{
			"git syspec diff",
			"git syspec diff auth",
			"git syspec diff --fetch",
		},
		Flags: []FlagHelp{
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache and diff against upstream latest"},
			{Name: "--context", Type: "int", Description: "Number of unified diff context lines (default: 3)"},

			{Name: "--spec", Type: "string", Group: "advanced", Description: "Legacy alias for positional <spec>"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"view": {
		Command: "view",
		Summary: "Open local offline read-only Spec Viewer in your browser (127.0.0.1)",
		Usage:   "git syspec view [<spec> | <remote-url> [<dir>...]] [options]",
		Examples: []string{
			"git syspec view",
			"git syspec view auth",
			"git syspec view https://github.com/andreac998/Git-SySpec-specs.git specs",
		},
		Flags: []FlagHelp{
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache on startup without mutating resolvedCommit"},
			{Name: "--port", Type: "int", Description: "Local TCP port on 127.0.0.1 (default: automatic free port)"},
			{Name: "--no-open", Type: "bool", Description: "Do not launch the default system browser automatically"},
			{Name: "--ref", Type: "string", Description: "Branch, tag, or commit to inspect in standalone remote mode"},

			{Name: "--remote", Type: "string", Group: "advanced", Description: "Legacy alias for positional <remote-url>"},
			{Name: "--dir", Type: "string[]", Group: "advanced", Description: "Legacy alias for positional <dir>... in standalone remote mode"},
			{Name: "--spec", Type: "string", Group: "advanced", Description: "Legacy alias for positional <spec>"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit startup metadata as strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
			{Name: "--force-unlock", Type: "bool", Group: "global", Description: "Recover a stale lock file"},
		},
	},
	"doctor": {
		Command: "doctor",
		Summary: "Run non-destructive environment and repository health diagnostics",
		Usage:   "git syspec doctor [options]",
		Examples: []string{
			"git syspec doctor",
			"git syspec doctor --network",
		},
		Flags: []FlagHelp{
			{Name: "--network", Type: "bool", Description: "Probe remote specs repository reachability and authentication"},

			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
		},
	},
	"completion": {
		Command: "completion",
		Summary: "Generate shell completion script for bash, zsh, fish, or powershell",
		Usage:   "git syspec completion <bash|zsh|fish|powershell> [options]",
		Examples: []string{
			"git syspec completion bash",
			"git syspec completion powershell",
		},
		Flags: []FlagHelp{
			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON containing shell and script"},
		},
	},
	"mcp": {
		Command: "mcp",
		Summary: "Run built-in Model Context Protocol (MCP) server over stdio JSON-RPC 2.0",
		Usage:   "git syspec mcp [<repo-dir>] [options]",
		Examples: []string{
			"git syspec mcp",
			"git syspec mcp /path/to/repo --read-only",
		},
		Flags: []FlagHelp{
			{Name: "--read-only", Type: "bool", Description: "Expose only read-only tools (drift, show, diff, doctor) and reject mutations"},

			{Name: "--repo", Type: "string", Group: "advanced", Description: "Legacy alias for positional <repo-dir>"},

			{Name: "--timeout", Type: "int", Group: "global", Description: "Override Git network timeout in seconds"},
		},
	},
	"version": {
		Command: "version",
		Summary: "Print git-syspec version and license information",
		Usage:   "git syspec version [options]",
		Flags: []FlagHelp{
			{Name: "--json", Type: "bool", Group: "global", Description: "Emit strictly valid JSON to stdout"},
		},
	},
}

func (a *App) runCommandHelp(cmd string, jsonMode bool) int {
	if cmd == "status" {
		cmd = "drift"
	}
	ch, ok := commandHelpCatalog[cmd]
	if !ok {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "help",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    errs.New(errs.ErrInvalidArgument, "unknown subcommand for help: "+cmd),
		})
	}
	if jsonMode {
		return WriteResponse(a.Stdout, a.Stderr, true, Envelope{
			Command:  ch.Command,
			OK:       true,
			ExitCode: errs.ExitOK,
			Data:     ch,
		})
	}
	fmt.Fprintf(a.Stdout, "git syspec %s - %s\n\nUsage:\n  %s\n", ch.Command, ch.Summary, ch.Usage)
	if len(ch.Examples) > 0 {
		fmt.Fprintln(a.Stdout, "\nExamples:")
		for _, ex := range ch.Examples {
			fmt.Fprintf(a.Stdout, "  %s\n", ex)
		}
	}

	var common, advanced, global []FlagHelp
	for _, fl := range ch.Flags {
		switch fl.Group {
		case "advanced":
			advanced = append(advanced, fl)
		case "global":
			global = append(global, fl)
		default:
			common = append(common, fl)
		}
	}

	printGroup := func(title string, list []FlagHelp) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(a.Stdout, "\n%s:\n", title)
		for _, fl := range list {
			fmt.Fprintf(a.Stdout, "  %-20s %-8s %s\n", fl.Name, "("+fl.Type+")", fl.Description)
		}
	}
	printGroup("Options", common)
	printGroup("Advanced / Compatibility Options", advanced)
	printGroup("Global Options", global)
	return errs.ExitOK
}

func sortedCommandNames() []string {
	return []string{
		"init",
		"drift",
		"start",
		"mark",
		"propose",
		"sync",
		"prune",
		"show",
		"diff",
		"view",
		"doctor",
		"completion",
		"mcp",
		"version",
		"help",
	}
}

func validSubcommandHelpArg(args []string) (string, bool) {
	for _, a := range args {
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a, true
	}
	return "", false
}
