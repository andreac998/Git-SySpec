# Google Antigravity Integration

Use the `antigravity` (or alias `agy`) preset to install an always-on workspace rule and the native Agent Skill (`.agents/skills/git-syspec/SKILL.md`) alongside `AGENTS.md`.

## 1. One-Command Setup

```bash
git syspec init --agent-preset antigravity
```

This idempotently creates or updates:
- `AGENTS.md` — single source of truth for project rules and the managed `git-syspec` lifecycle protocol.
- `.agents/rules/git-syspec.md` — workspace rule with `trigger: always_on` frontmatter pointing to `AGENTS.md`.
- `.agents/skills/git-syspec/SKILL.md` — progressive-disclosure Agent Skill discovered automatically by Antigravity.

*(Alternatively, install the portable skill globally or per-project via `npx skills add andreac998/Git-SySpec`.)*

## 2. Optional Native MCP Integration (`mcp_config.json`)

To expose `git-syspec` tools (`syspec_drift`, `syspec_show`, `syspec_diff`, `syspec_start`, `syspec_mark`, `syspec_propose`, `syspec_sync`) directly in Antigravity, add `git-syspec` to your Antigravity `mcp_config.json`:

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

*(Add `"--read-only"` to `args` for review/analysis-only sessions.)*

## 3. Keeping Rules Up to Date

Re-running `git syspec init --agent-preset antigravity` (or `git syspec init --agent-preset auto`) updates only the managed `<!-- syspec:start -->` ... `<!-- syspec:end -->` sections while preserving any custom frontmatter or notes outside the markers.
