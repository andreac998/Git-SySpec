# Cross-Session Anti-Loop Patterns

Autonomous coding agents frequently get trapped in loops across sessions: opening duplicate PRs, amending marked commits, mutating pinned refs mid-task, or retrying broken tests indefinitely. `git-syspec` prevents these failure modes structurally.

## 1. Duplicate Proposal Prevention (`openProposals`)

Every `git syspec drift --json` report inspects both local `syspec/*` branches and `.git/syspec/proposals/*.patch` metadata, automatically filtering out proposals already merged into `resolvedCommit`.

- **Rule:** Before invoking `git syspec propose`, agents check `data.openProposals`. If a proposal already exists for the target `specPath`, the agent skips creating a duplicate and informs the developer.
- **Cleanup:** Once merged, `git syspec sync --prune` advances `resolvedCommit` and removes obsolete local proposal artifacts.

## 2. Team & Multi-Agent Work Coordination (`BUILDING`)

When a developer or agent starts working on an `UNKNOWN` or `SPEC_DRIFT` specification, running `git syspec start --spec <path> --stage` records `status: "building"` with `assignee`, `branch`, and `startedAt`.

- Other agents inspecting `drift --json` see `BUILDING` immediately and avoid duplicating work already claimed by someone else.
- If a second user attempts `git syspec start` on the same spec without `--force`, `git-syspec` fails deterministically with `SPEC_ALREADY_BUILDING`.

## 3. Clean Commit Separation (`configDirty` & No `--amend`)

`git syspec mark --stage --json` returns `configDirty: true` whenever `.syspec.json` has uncommitted changes, reminding the agent to commit `.syspec.json` separately (`chore(syspec): ...`) rather than amending the code commit (which would rewrite its SHA and trigger `COMMIT_ORPHANED`).

## 4. Hook & Test Failure Caps

- **Hook failures (`HOOK_INTERRUPTED` / `COMMIT_FAILED`):** Never bypass local Git hooks with `--no-verify`; surface the error and fix the root cause.
- **Test retry cap:** Fix root causes and retry failing builds or tests at most **2 times** before stopping to ask a human developer.
