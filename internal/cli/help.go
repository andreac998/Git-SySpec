package cli

import (
	"fmt"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// FlagHelp documents one CLI option in structured `--help` / `--json` output.
type FlagHelp struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "bool", "string", "int", "string[]"
	Description string `json:"description"`
}

// CommandHelp describes a subcommand for `git syspec <cmd> --help` and `git syspec help <cmd>`.
type CommandHelp struct {
	Command string     `json:"command"`
	Summary string     `json:"summary"`
	Usage   string     `json:"usage"`
	Flags   []FlagHelp `json:"flags"`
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
		Summary: "Initialize or migrate .syspec.json, specs-repo (remote|embedded), and agent instruction files",
		Usage:   "git syspec init [--mode remote|embedded] [--remote <url>] [--ref <ref>] [--embedded-dir <dir>] [--specs <path|glob>...] [--agent-preset <preset>...] [flags]",
		Flags: []FlagHelp{
			{Name: "--mode", Type: "string", Description: "Specs repository mode: remote or embedded"},
			{Name: "--remote", Type: "string", Description: "Remote specs repository URL (no embedded credentials)"},
			{Name: "--ref", Type: "string", Description: "Pinned branch, tag, or commit in remote specs-repo (default: main)"},
			{Name: "--embedded-dir", Type: "string", Description: "Local directory for isolated embedded specs repository"},
			{Name: "--specs", Type: "string[]", Description: "Spec root files, directories (trailing '/'), or globs (e.g. specs/**/*.md)"},
			{Name: "--dir", Type: "string[]", Description: "Directory to track without glob syntax (repeatable, e.g. --dir specs)"},
			{Name: "--base-branch", Type: "string", Description: "Code repository base branch for UNMERGED_COMMIT signals (auto-detected on fresh init)"},
			{Name: "--repo-scope", Type: "string", Description: "1:N repository scope filter for drift: all (default) or this-repo"},
			{Name: "--this-repo", Type: "bool", Description: "Shorthand for --repo-scope this-repo"},
			{Name: "--agent-file", Type: "string", Description: "Primary agent instructions file path (default: AGENTS.md)"},
			{Name: "--agent-preset", Type: "string[]", Description: "Agent instruction presets: aaif, claude, copilot, cursor, windsurf, all"},
			{Name: "--template", Type: "string", Description: "Initial template for new AGENTS.md: none or standard"},
			{Name: "--shared-files", Type: "string[]", Description: "Glob patterns ignored by CODE_SHIFTED (supports !negation)"},
			{Name: "--include", Type: "string[]", Description: "Include filter globs for specs indexing"},
			{Name: "--exclude", Type: "string[]", Description: "Exclude filter globs for specs indexing"},
			{Name: "--symlink-policy", Type: "string", Description: "Symlink policy: exclude or hash-target"},
			{Name: "--repair", Type: "bool", Description: "Repair malformed .syspec.json from defaults"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale repository or cache lock"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"drift": {
		Command: "drift",
		Summary: "Detect specification status (ALIGNED, UNKNOWN, BUILDING, SPEC_DRIFT), open proposals, and anomalies",
		Usage:   "git syspec drift [--fetch] [--this-repo | --all-repos] [--branch <name>] [--fail-on-drift] [--fail-on-unknown] [--strict-heuristics] [--status <csv>] [--format human|json|markdown|github] [flags]",
		Flags: []FlagHelp{
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache to detect upstream updates without mutating resolvedCommit"},
			{Name: "--this-repo", Type: "bool", Description: "Skip unmapped specs whose YAML frontmatter repo/repos URLs target only other repositories"},
			{Name: "--all-repos", Type: "bool", Description: "Include specs targeting other repositories even when repoScope=this-repo is configured"},
			{Name: "--branch", Type: "string", Description: "Filter displayed specs by implementation or building branch"},
			{Name: "--fail-on-drift", Type: "bool", Description: "Exit with code 2 when blocking drift is detected"},
			{Name: "--fail-on-unknown", Type: "bool", Description: "Treat UNKNOWN specs as blocking when combined with --fail-on-drift"},
			{Name: "--strict-heuristics", Type: "bool", Description: "Treat CODE_SHIFTED and REVERTED_COMMIT as blocking drift"},
			{Name: "--status", Type: "string[]", Description: "Filter displayed specs by status (CSV or repeatable, e.g. UNKNOWN,BUILDING)"},
			{Name: "--format", Type: "string", Description: "Output format: human (default), json, markdown, or github"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout (alias for --format json)"},
		},
	},
	"start": {
		Command: "start",
		Summary: "Mark a specification as BUILDING (in progress by a team member) or release with --cancel",
		Usage:   "git syspec start [<spec> | --spec <path|name|sha256>] [--assignee <name>] [--branch <branch>] [--note <text>] [--force] [--cancel] [--stage | --commit-config] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string", Description: "Canonical spec path, unique short name, or SHA-256 prefix (optional if passed positionally)"},
			{Name: "--assignee", Type: "string", Description: "Team member claiming the spec (default: git config user.name/email)"},
			{Name: "--branch", Type: "string", Description: "Working branch name (default: current Git branch)"},
			{Name: "--note", Type: "string", Description: "Optional short progress note"},
			{Name: "--force", Type: "bool", Description: "Reassign a spec already in BUILDING status by another assignee"},
			{Name: "--cancel", Type: "bool", Description: "Clear BUILDING status and restore previous state (UNKNOWN/ALIGNED/SPEC_DRIFT)"},
			{Name: "--stage", Type: "bool", Description: "Run git add .syspec.json after saving"},
			{Name: "--commit-config", Type: "bool", Description: "Stage and commit .syspec.json in a dedicated commit (respects Git hooks)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"mark": {
		Command: "mark",
		Summary: "Bind one or more canonical specifications to a reachable code commit (defaults to HEAD and current branch)",
		Usage:   "git syspec mark [<spec>... | --spec <path|name|sha256>... | --all-building] [--commit <sha|ref>] [--branch <name>] [--files-mode replace|merge] [--stage | --commit-config] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string[]", Description: "Canonical spec path, unique short name, or SHA-256 prefix (repeatable; optional if passed positionally)"},
			{Name: "--all-building", Type: "bool", Description: "Mark all BUILDING specifications for the current branch in one atomic update"},
			{Name: "--commit", Type: "string", Description: "Code commit SHA or ref reachable from HEAD (default: HEAD)"},
			{Name: "--branch", Type: "string", Description: "Implementation branch name recorded in .syspec.json (default: current Git branch)"},
			{Name: "--files", Type: "string[]", Description: "Override or filter mapped code files"},
			{Name: "--files-mode", Type: "string", Description: "How to update mapped files: merge (default) or replace"},
			{Name: "--watch", Type: "string[]", Description: "Per-spec glob patterns monitored for CODE_SHIFTED"},
			{Name: "--shared-files", Type: "string[]", Description: "Per-spec shared file ignore patterns (supports !negation)"},
			{Name: "--stage", Type: "bool", Description: "Run git add .syspec.json after saving"},
			{Name: "--commit-config", Type: "bool", Description: "Stage and commit .syspec.json in a dedicated commit (respects Git hooks)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"propose": {
		Command: "propose",
		Summary: "Prepare an isolated spec update proposal (branch + patch, optional --push --create-pr)",
		Usage:   "git syspec propose [<spec> | --spec <path|name|sha256>] [--new] [--stdin | --content-file <file> | --patch <file>] [--repo <url>... | --this-repo] [--message <msg>] [--push] [--create-pr] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string", Description: "Target specification path, unique short name, or SHA-256 prefix (optional if passed positionally)"},
			{Name: "--new", Type: "bool", Description: "Propose a brand new specification file"},
			{Name: "--stdin", Type: "bool", Description: "Read proposed specification content from standard input (alias: --content-file -)"},
			{Name: "--content-file", Type: "string", Description: "Local file containing the proposed specification content (use '-' for stdin)"},
			{Name: "--patch", Type: "string", Description: "Unified patch file to apply to the specification"},
			{Name: "--repo", Type: "string[]", Description: "Canonical target repository URL injected into YAML frontmatter on --new (repeatable)"},
			{Name: "--this-repo", Type: "bool", Description: "Inject current code repository origin URL into YAML frontmatter on --new"},
			{Name: "--message", Type: "string", Description: "Commit message for the proposal commit"},
			{Name: "--title", Type: "string", Description: "Pull/Merge Request title"},
			{Name: "--body", Type: "string", Description: "Pull/Merge Request description"},
			{Name: "--base-sha", Type: "string", Description: "Expected base spec SHA-256 guard"},
			{Name: "--push", Type: "bool", Description: "Push the proposal branch to the remote specs repository"},
			{Name: "--create-pr", Type: "bool", Description: "Create or update a PR/MR via gh or glab (implies --push)"},
			{Name: "--fetch", Type: "bool", Description: "Fetch upstream before verifying UPSTREAM_SPEC_CHANGED"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"sync": {
		Command: "sync",
		Summary: "Fetch and advance specs resolvedCommit (with optional --ref, --stage, --commit-config, --prune)",
		Usage:   "git syspec sync [--ref <ref>] [--stage | --commit-config] [--prune] [--allow-diverged] [flags]",
		Flags: []FlagHelp{
			{Name: "--ref", Type: "string", Description: "Switch pinnedRef to a different branch, tag, or commit"},
			{Name: "--stage", Type: "bool", Description: "Run git add .syspec.json after saving"},
			{Name: "--commit-config", Type: "bool", Description: "Stage and commit .syspec.json in a dedicated commit (respects Git hooks)"},
			{Name: "--prune", Type: "bool", Description: "Remove merged local proposal patches and syspec/* branches"},
			{Name: "--allow-diverged", Type: "bool", Description: "Accept non-fast-forward upstream history rewrite (REF_DIVERGED)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"prune": {
		Command: "prune",
		Summary: "Remove merged or orphaned local proposal patches and syspec/* branches",
		Usage:   "git syspec prune [--dry-run] [--all] [flags]",
		Flags: []FlagHelp{
			{Name: "--dry-run", Type: "bool", Description: "Preview proposals that would be removed without deleting them"},
			{Name: "--all", Type: "bool", Description: "Remove all local proposal artifacts regardless of merge status"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"show": {
		Command: "show",
		Summary: "Display canonical specification content or directory manifest zero-checkout",
		Usage:   "git syspec show [<spec> | --spec <path|name|sha256>] [--file <relPath>] [--ref <commit|ref>] [--max-bytes <n>] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string", Description: "Canonical spec path, unique short name, or SHA-256 prefix (optional if passed positionally)"},
			{Name: "--file", Type: "string", Description: "Relative file path inside a directory specification"},
			{Name: "--ref", Type: "string", Description: "Read specification from an explicit commit or ref in specs-repo"},
			{Name: "--max-bytes", Type: "int", Description: "Maximum content bytes to return (default: 1048576)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"diff": {
		Command: "diff",
		Summary: "Show unified diff between the marked specification version and the current/upstream version",
		Usage:   "git syspec diff [<spec> | --spec <path|name|sha256>] [--fetch] [--context <lines>] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string", Description: "Canonical spec path, unique short name, or SHA-256 prefix (optional if passed positionally)"},
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache and diff against upstream latest"},
			{Name: "--context", Type: "int", Description: "Number of unified diff context lines (default: 3)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"view": {
		Command: "view",
		Summary: "Open local offline read-only Spec Viewer in your browser (127.0.0.1)",
		Usage:   "git syspec view [<spec> | --spec <path|name|sha256>] [--port <n>] [--no-open] [--fetch] [--remote <url> --ref <ref> --dir <dir>...] [flags]",
		Flags: []FlagHelp{
			{Name: "--spec", Type: "string", Description: "Optional spec path, unique short name, or SHA-256 prefix to pre-select"},
			{Name: "--port", Type: "int", Description: "Local TCP port on 127.0.0.1 (default: 0 for automatic free port)"},
			{Name: "--no-open", Type: "bool", Description: "Do not launch the default system browser automatically"},
			{Name: "--fetch", Type: "bool", Description: "Fetch remote specs cache on startup without mutating resolvedCommit"},
			{Name: "--remote", Type: "string", Description: "Standalone mode: browse a remote specs repository URL without a code repository"},
			{Name: "--ref", Type: "string", Description: "Branch, tag, or commit to inspect in standalone --remote mode"},
			{Name: "--dir", Type: "string[]", Description: "Optional directory to browse in standalone --remote mode (repeatable, e.g. --dir specs)"},
			{Name: "--force-unlock", Type: "bool", Description: "Recover a stale lock file"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit startup metadata as strictly valid JSON to stdout"},
		},
	},
	"doctor": {
		Command: "doctor",
		Summary: "Run non-destructive environment and repository health diagnostics",
		Usage:   "git syspec doctor [--network] [--timeout <sec>] [--json]",
		Flags: []FlagHelp{
			{Name: "--network", Type: "bool", Description: "Probe remote specs repository reachability and authentication"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
	"completion": {
		Command: "completion",
		Summary: "Generate shell completion script for bash, zsh, fish, or powershell",
		Usage:   "git syspec completion <bash|zsh|fish|powershell> [--json]",
		Flags: []FlagHelp{
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON containing shell and script"},
		},
	},
	"mcp": {
		Command: "mcp",
		Summary: "Run built-in Model Context Protocol (MCP) server over stdio JSON-RPC 2.0",
		Usage:   "git syspec mcp [--repo <dir>] [--read-only] [--timeout <sec>]",
		Flags: []FlagHelp{
			{Name: "--repo", Type: "string", Description: "Confine all MCP operations to a specific Git repository directory"},
			{Name: "--read-only", Type: "bool", Description: "Expose only read-only tools (drift, show, diff, doctor) and reject mutations"},
			{Name: "--timeout", Type: "int", Description: "Override Git network timeout in seconds"},
		},
	},
	"version": {
		Command: "version",
		Summary: "Print git-syspec version and license information",
		Usage:   "git syspec version [--json]",
		Flags: []FlagHelp{
			{Name: "--json", Type: "bool", Description: "Emit strictly valid JSON to stdout"},
		},
	},
}

func (a *App) runCommandHelp(cmd string, jsonMode bool) int {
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
	fmt.Fprintf(a.Stdout, "git syspec %s - %s\n\nUsage:\n  %s\n\nFlags:\n", ch.Command, ch.Summary, ch.Usage)
	for _, fl := range ch.Flags {
		fmt.Fprintf(a.Stdout, "  %-20s %-8s %s\n", fl.Name, "("+fl.Type+")", fl.Description)
	}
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
