# Pi (`pi-coding-agent`) Integration

`pi-coding-agent` natively discovers `AGENTS.md` and Agent Skills in `.pi/skills/` (as well as `.agents/skills/`). Use the `pi` preset to wire both in one command.

## 1. One-Command Setup

```bash
git syspec init --agent-preset pi
```

This idempotently creates or updates:
- `AGENTS.md` — automatically loaded by Pi at session start as the single source of truth.
- `.pi/skills/git-syspec/SKILL.md` — project-local Agent Skill directly invocable via `/skill:git-syspec`.

### Global Skill Installation (Optional)
To make `git-syspec` available across all your repositories in Pi:
- Install via the Agent Skills CLI:
  ```bash
  npx skills add andreac998/Git-SySpec
  ```
- Or copy `skills/git-syspec/SKILL.md` into `~/.pi/agent/skills/git-syspec/SKILL.md`.

## 2. Everyday Workflow in Pi

- Ask Pi to run `/skill:git-syspec` (or simply ask it to check spec drift) at task start.
- Pi inspects `git syspec drift --json`, reads drifted specs with `git syspec diff` / `git syspec show <spec>`, commits code first, and binds the spec with `git syspec mark <spec>` (which auto-commits `.syspec.json` cleanly).
- Re-running `git syspec init --agent-preset pi` (or `--agent-preset auto`) refreshes only the managed `<!-- syspec:start -->` ... `<!-- syspec:end -->` sections and preserves custom notes outside the markers.
