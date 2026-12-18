# Visual Studio Code Integration

Use the `vscode` preset (which extends `copilot`) to configure Copilot instructions, native `.github/skills/` Agent Skills, and `.vscode/mcp.json` (using VS Code's `"servers"` schema) in one command.

## 1. One-Command Setup (Instructions + Skill + MCP)

```bash
git syspec init --agent-preset vscode --mcp
```

This idempotently creates or updates:
- `AGENTS.md` — single source of truth for project rules and `git-syspec` lifecycle discipline.
- `.github/copilot-instructions.md` — compact adapter pointing VS Code Copilot Chat & Agent Mode to `AGENTS.md`.
- `.github/skills/git-syspec/SKILL.md` — native VS Code Agent Skill.
- `.vscode/mcp.json` *(when `--mcp` is passed)* — non-destructively merges `"git-syspec"` under `"servers"` with `"type": "stdio"`, preserving all other configured MCP servers.

*(You can also install the skill via `npx skills add andreac998/Git-SySpec`.)*

## 2. Pair with the Official VS Code Extension

Combine the `vscode` preset with the official [VS Code & Open VSX Extension (`git-syspec-vscode`)](https://github.com/andreac998/git-syspec-vscode) for:
- Live Status Bar drift indicator (`ALIGNED`, `BUILDING`, `UNKNOWN`, `SPEC_DRIFT`).
- Sidebar specification explorer with one-click side-by-side spec diffs.
- Built-in offline `.syspec.json` JSON Schema validation.

## 3. Manual `.vscode/mcp.json` Reference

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
