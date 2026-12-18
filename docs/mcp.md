# Native MCP Server (`git syspec mcp`)

`git-syspec` ships with a built-in **Model Context Protocol (MCP)** server over `stdio` JSON-RPC 2.0 — zero Node.js, zero Python, and zero extra dependencies. Any MCP-compatible coding agent or IDE can query specification drift, read/diff specs zero-checkout, claim `BUILDING` work, mark commits, and prepare proposals as first-class tools.

## Quick Start

```bash
git syspec mcp [<repo-dir>] [--read-only] [--timeout <sec>]
```

Or scaffold the right MCP config JSON for your tool automatically (non-destructive merge preserving existing servers):

```bash
git syspec init --agent-preset auto --mcp
# e.g. writes .vscode/mcp.json ("servers"), .omp/mcp.json, .mcp.json, or .cursor/mcp.json
```

- `<repo-dir>` (or legacy `--repo <dir>`): confines every tool and resource call to the given repository directory (any path outside is rejected with `PATH_OUT_OF_BOUNDS`).
- `--read-only`: hides and rejects all mutation tools (`syspec_start`, `syspec_mark`, `syspec_propose`, `syspec_sync`) with `READ_ONLY_MODE`. Recommended for analysis-only agents or sensitive environments.
- `--timeout <sec>`: overrides Git network timeouts.

## Exposed Capabilities

### Tools
| Tool | Mode | Purpose |
| :--- | :--- | :--- |
| `syspec_drift` | Read-only | Inspect status (`ALIGNED`, `UNKNOWN`, `BUILDING`, `SPEC_DRIFT`), `openProposals`, `specs` filter, `thisRepo`/`allRepos` 1:N scope, `branch` filter, and warnings |
| `syspec_show` | Read-only | Read canonical spec content, directory manifest, or individual directory `file` (`<dir>/<file>` or `file`) zero-checkout |
| `syspec_diff` | Read-only | Unified diff for all drifted specs (when `spec` is omitted) or a specific spec revision |
| `syspec_doctor` | Read-only | Run environment and repository health diagnostics |
| `syspec_start` | Mutation | Claim a spec as `BUILDING` (auto-commits `.syspec.json`; optional `noCommit`/`stage`) or release with `cancel: true` |
| `syspec_mark` | Mutation | Bind spec(s) (or active `BUILDING` specs when `spec` is omitted) to latest code commit, or remove obsolete mappings (`remove` / `removeMissing`), and auto-commit `.syspec.json` |
| `syspec_propose` | Mutation | Create an isolated proposal branch + patch from inline `content` (`new`, auto `repo:` frontmatter under `this-repo` / `allRepos` opt-out, `createPr` implies `push`) |
| `syspec_sync` | Mutation | Advance `resolvedCommit` (auto-prunes merged proposals and auto-commits `.syspec.json`; optional `ref`, `noPrune`, `noCommit`, `stage`) |

### Resources
- `syspec://config` — normalized `.syspec.json`
- `syspec://specs` — indexed specifications with current status
- `syspec://spec/<specPath>` — canonical content of a single specification zero-checkout

### Prompts
- `align-spec-drift` — end-to-end spec alignment protocol
- `propose-spec-change` — anti-loop proposal checklist with human confirmation gate

## Client Configurations

### Claude Code
```bash
claude mcp add git-syspec -- git-syspec mcp
```
Or in `.mcp.json`:
```json
{
  "mcpServers": {
    "git-syspec": {
      "command": "git-syspec",
      "args": ["mcp"]
    }
  }
}
```

### Claude Desktop (`claude_desktop_config.json`)
```json
{
  "mcpServers": {
    "git-syspec": {
      "command": "git-syspec",
      "args": ["mcp", "/path/to/your/repo"]
    }
  }
}
```

### Cursor (`.cursor/mcp.json`)
```json
{
  "mcpServers": {
    "git-syspec": {
      "command": "git-syspec",
      "args": ["mcp"]
    }
  }
}
```

### Google Antigravity (`mcp_config.json`)
```json
{
  "mcpServers": {
    "git-syspec": {
      "command": "git-syspec",
      "args": ["mcp"]
    }
  }
}
```

### OMP / `oh-my-pi` (`.omp/mcp.json`)
Generate automatically via `git syspec init --agent-preset omp --mcp`, or configure manually:
```json
{
  "mcpServers": {
    "git-syspec": {
      "command": "git-syspec",
      "args": ["mcp"]
    }
  }
}
```

### VS Code Copilot (`.vscode/mcp.json`)
Generate automatically via `git syspec init --agent-preset vscode --mcp`, or configure manually:
```json
{
  "servers": {
    "git-syspec": {
      "type": "stdio",
      "command": "git-syspec",
      "args": ["mcp"]
    }
  }
}
```

### Read-Only Mode (Recommended for Review / Analysis Agents)
```json
{
  "mcpServers": {
    "git-syspec-ro": {
      "command": "git-syspec",
      "args": ["mcp", "--read-only"]
    }
  }
}
```
