# Cursor Integration

Use the `cursor` preset to install an always-applied Cursor project rule that stays synchronized with `AGENTS.md`.

## Setup

```bash
git syspec init --agent-preset cursor
```

This creates `.cursor/rules/git-syspec.mdc` with valid Cursor YAML frontmatter:

```yaml
---
description: Operational protocol for git-syspec specification synchronization and anti-loop guards
alwaysApply: true
---
```

followed by the managed `<!-- syspec:start -->` ... `<!-- syspec:end -->` adapter block.

## Preserving Custom Frontmatter

If you customize `description`, `globs`, or `alwaysApply` in `.cursor/rules/git-syspec.mdc` — or add project-specific notes outside the markers — re-running `git syspec init --agent-preset cursor` updates **only** the content between `<!-- syspec:start -->` and `<!-- syspec:end -->` and preserves your YAML frontmatter verbatim.

## Agent Mode Tips

- Cursor Agent mode automatically picks up `.cursor/rules/git-syspec.mdc` at session start.
- For zero-shell tool invocations, configure `git syspec mcp` in `.cursor/mcp.json` (see [docs/mcp.md](../mcp.md)).
