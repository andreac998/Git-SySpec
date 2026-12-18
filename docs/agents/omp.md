# OMP (`oh-my-pi`) Integration

Use the `omp` preset to configure `oh-my-pi` with a sticky rule, native `.omp/skills/` Agent Skill, and optional project-local `.omp/mcp.json` scaffolding.

## 1. One-Command Setup (Rules + Skill + MCP)

```bash
git syspec init --agent-preset omp --mcp
```

This idempotently creates or updates:
- `AGENTS.md` — single source of truth for repository architecture and `git-syspec` guardrails.
- `.omp/rules/git-syspec.md` — sticky OMP rule referencing `AGENTS.md` (with `alwaysApply: true` frontmatter preserved on updates).
- `.omp/skills/git-syspec/SKILL.md` — native OMP Agent Skill.
- `.omp/mcp.json` *(when `--mcp` is passed)* — merges `"git-syspec"` into `"mcpServers"` without overwriting any existing MCP servers.

*(You can also install the portable skill via `npx skills add andreac998/Git-SySpec`.)*

## 2. Manual `.omp/mcp.json` Reference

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

## 3. Verification

Run `git syspec doctor` or `git syspec drift` to verify marker integrity across `AGENTS.md`, `.omp/rules/git-syspec.md`, and `.omp/skills/git-syspec/SKILL.md`.
