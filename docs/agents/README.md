# Multi-Agent Integration Guide

`git-syspec` uses a **Single Source of Truth** model so coding agents stay aligned without duplicating project rules across tool-specific files.

## Single Source of Truth

- **`AGENTS.md` (AAIF standard)** holds your project's build/test commands, architectural boundaries, and the full managed `git-syspec` protocol (`<!-- syspec:start -->` ... `<!-- syspec:end -->`).
- Tool-specific presets generate compact, idempotent adapters that reference `AGENTS.md` and enforce the same anti-loop guards. User content outside the markers (including custom YAML frontmatter in Cursor `.mdc` files) is always preserved.

## Compatibility Matrix

| Agent / Tool | Preset Flag | Generated File | Portable Skill Support | Guide |
| :--- | :--- | :--- | :--- | :--- |
| AAIF / OpenAI Codex / Antigravity | `--agent-preset aaif` *(default)* | `AGENTS.md` | `skills/git-syspec/SKILL.md` | [Anti-Loop Patterns](anti-loop-patterns.md) |
| Claude Code | `--agent-preset claude` | `CLAUDE.md` | `.claude/skills/git-syspec/SKILL.md` | [Claude Code Guide](claude-code.md) |
| GitHub Copilot | `--agent-preset copilot` | `.github/copilot-instructions.md` | Custom instructions | [Copilot Guide](copilot.md) |
| Cursor | `--agent-preset cursor` | `.cursor/rules/git-syspec.mdc` | `.cursor/rules/` | [Cursor Guide](cursor.md) |
| Windsurf | `--agent-preset windsurf` | `.windsurf/rules/git-syspec.md` | `.windsurf/rules/` | [Anti-Loop Patterns](anti-loop-patterns.md) |
| All presets | `--agent-preset all` | All 5 files above | `skills/git-syspec/SKILL.md` | — |

## Quick Setup

```bash
# Enable Copilot, Claude Code, and Cursor alongside AGENTS.md
git syspec init --agent-preset copilot,claude,cursor

# Or enable all supported presets at once
git syspec init --agent-preset all --template standard
```

`git syspec init` records managed paths in `agentFiles` inside `.syspec.json`. Subsequent `git syspec drift` and `git syspec doctor` runs verify marker integrity across every configured agent file.
