# Multi-Agent Integration Guide

`git-syspec` uses a **Single Source of Truth** model aligned with the open **`AGENTS.md` (AAIF)** and **`SKILL.md` (Agent Skills)** standards so coding agents stay synchronized without duplicating project rules across tool-specific files.

## Single Source of Truth

- **`AGENTS.md` (AAIF standard)** holds your project's build/test commands, architectural boundaries, and the full managed `git-syspec` protocol (`<!-- syspec:start -->` ... `<!-- syspec:end -->`).
- Tool-specific presets generate compact, idempotent adapters **plus** each platform's native `SKILL.md` (and optional non-destructive `--mcp` JSON scaffolding). User content outside the markers (including custom YAML frontmatter) is always preserved.

## Compatibility Matrix

| Agent / IDE | Preset (`--agent-preset`) | Generated Rule / Adapter | Native `SKILL.md` Path | MCP Config (`--mcp`) | Guide |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **AAIF / Codex / Universal** | `aaif` *(default)* | `AGENTS.md` | `.agents/skills/git-syspec/SKILL.md` | `.mcp.json` | [Anti-Loop Patterns](anti-loop-patterns.md) |
| **Google Antigravity** | `antigravity` *(alias `agy`)* | `.agents/rules/git-syspec.md` | `.agents/skills/git-syspec/SKILL.md` | `mcp_config.json` | [Antigravity Guide](antigravity.md) |
| **Pi (`pi-coding-agent`)** | `pi` | `AGENTS.md` | `.pi/skills/git-syspec/SKILL.md` | CLI / Pi skill | [Pi Guide](pi.md) |
| **OMP (`oh-my-pi`)** | `omp` | `.omp/rules/git-syspec.md` | `.omp/skills/git-syspec/SKILL.md` | `.omp/mcp.json` | [OMP Guide](omp.md) |
| **Visual Studio Code** | `vscode` | `.github/copilot-instructions.md` | `.github/skills/git-syspec/SKILL.md` | `.vscode/mcp.json` | [VS Code Guide](vscode.md) |
| **GitHub Copilot** | `copilot` | `.github/copilot-instructions.md` | `.github/skills/git-syspec/SKILL.md` | `.vscode/mcp.json` | [Copilot Guide](copilot.md) |
| **Claude Code** | `claude` | `CLAUDE.md` | `.claude/skills/git-syspec/SKILL.md` | `.mcp.json` | [Claude Code Guide](claude-code.md) |
| **Cursor** | `cursor` | `.cursor/rules/git-syspec.mdc` | `.agents/skills/git-syspec/SKILL.md` | `.cursor/mcp.json` | [Cursor Guide](cursor.md) |
| **Windsurf** | `windsurf` | `.windsurf/rules/git-syspec.md` | `.agents/skills/git-syspec/SKILL.md` | Windsurf MCP | [Anti-Loop Patterns](anti-loop-patterns.md) |
| **Auto-detect repo tools** | `auto` | Only detected agent/IDE dirs | Matching native `SKILL.md` | Matching MCP files | — |
| **All presets** | `all` | All rules & adapters above | All native `SKILL.md` paths | All project MCP files | — |

## Quick Setup

```bash
# Auto-detect agent/IDE folders already present in your repo (.agents/, .pi/, .omp/, .vscode/, .claude/, .cursor/, .windsurf/)
git syspec init --agent-preset auto --mcp

# Or pick specific platforms explicitly
git syspec init --agent-preset antigravity,pi,omp,vscode,claude --mcp

# Or install the portable Agent Skill directly via skills.sh / npx
npx skills add andreac998/Git-SySpec
```

`git syspec init` records all managed rule and skill paths in `agentFiles` inside `.syspec.json`. Subsequent `git syspec drift` and `git syspec doctor` runs verify marker integrity across every configured file.
