# GitHub Copilot Integration

Use the `copilot` preset to keep GitHub Copilot Chat, Workspace, and PR Reviews synchronized with your canonical specifications.

## Setup

```bash
git syspec init --agent-preset copilot
```

This creates or updates `.github/copilot-instructions.md` with an idempotent managed adapter (`<!-- syspec:start -->` ... `<!-- syspec:end -->`) that points Copilot to `AGENTS.md` and enforces the `git-syspec` lifecycle.

## Recommended Workflow

1. **Before editing:** Ask Copilot to inspect `git syspec drift --json` and read drifted specs via `git syspec diff` / `git syspec show <spec>`.
2. **PR reviews:** Combine `.github/copilot-instructions.md` with `git syspec drift --format markdown` in GitHub Actions so Copilot PR reviews see both code diffs and specification alignment status.
3. **Commit discipline:** Commit code changes first, then run `git syspec mark <spec>` (or bare `git syspec mark` after `start`) — `.syspec.json` is committed in its own isolated `chore(syspec)` commit automatically.

## Example Prompts

- *"Run `git syspec drift --json`, inspect any `SPEC_DRIFT` with `git syspec diff`, and list the required code changes."*
- *"Check `git syspec drift --status UNKNOWN,BUILDING` and summarize which specs are available to implement."*
