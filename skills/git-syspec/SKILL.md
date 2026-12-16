---
name: git-syspec
description: Synchronize code with canonical Git-tracked specifications (.syspec.json) using git-syspec drift, show, diff, start, mark, propose, and sync with cross-session anti-loop guards.
---

# `git-syspec` Agent Skill

Use this skill whenever a repository contains a `.syspec.json` file or the user asks to check specification drift, implement a specification, claim work in progress, or propose a specification change.

## 1. Task Start (Mandatory Read-Only Inspection)

1. Run:
   ```bash
   git syspec drift --json
   ```
   - Never silently mutate the pinned specification ref (`pinnedRef` / `resolvedCommit`) mid-task.
2. Interpret each entry in `data.specs`:
   - **`SPEC_DRIFT`**: An already-implemented specification changed upstream. Inspect exact changes with `git syspec diff --spec <specPath> --json` and `git syspec show --spec <specPath> --json`.
   - **`UNKNOWN`**: A discovered specification has no mapped implementation yet. Read it via `git syspec show --spec <specPath> --json`.
   - **`BUILDING`**: Another team member or agent is actively implementing the specification (see `building.assignee`, `building.branch`, `building.note`). Do not duplicate their work; coordinate with the developer first.
   - **`CODE_SHIFTED`, `REVERTED_COMMIT`, `UNMERGED_COMMIT`**: Heuristic/informational signals — evaluate them carefully, do not treat them as automatic hard blockers.
3. Optional team coordination: when starting implementation of an `UNKNOWN` or `SPEC_DRIFT` specification in a shared repo, claim it with:
   ```bash
   git syspec start --spec <specPath> --stage --json
   ```

## 2. Cross-Session Anti-Loop Guards

- **Check `openProposals` before proposing:** Always inspect `data.openProposals` from `git syspec drift --json` so you never create duplicate proposal branches or PRs across sessions.
- **Retry cap on test failures:** If tests or builds fail, inspect the error output, fix the root cause, and retry **at most 2 times**. If still failing, stop and ask the developer.
- **Never bypass Git hooks:** Never pass `--no-verify`. If a hook blocks or modifies a commit (`HOOK_INTERRUPTED` / `COMMIT_FAILED`), diagnose and fix the underlying issue.

## 3. Human-in-the-Loop Confirmation Gates

Always stop and ask the developer for explicit confirmation before:
1. Acting on structural anomalies: `SPEC_REMOVED`, `COMMIT_ORPHANED`, `REF_DIVERGED`, `FILTER_CHANGED`, `CASE_MISMATCH`.
2. Running `git syspec propose` — especially with `--new`, `--push`, or `--create-pr`.
3. Running `git syspec sync --allow-diverged` or switching `--ref`.

After specification PRs are merged upstream, advance and clean up local proposal artifacts with:
```bash
git syspec sync --prune --json
```

## 4. Task Closure (Strict Commit Separation)

1. Run the project's test suite and verify all checks pass.
2. Commit **code changes first** (never mix `.syspec.json` into the code commit):
   ```bash
   git add <code-files>
   git commit -m "<type>(<scope>): <imperative summary>"
   ```
3. Bind the specification to the new commit SHA and stage `.syspec.json` (or pass `--commit-config` to commit `.syspec.json` directly while respecting Git hooks):
   ```bash
   git syspec mark --spec <specPath> --commit HEAD --files-mode merge --stage --json
   ```
   *(Marking automatically clears any `BUILDING` status, records the implementation `branch` and `history`, and stores `specCommitSha` for O(1) future diffs. For interactive terminal usage, `<spec>` can also be passed positionally and resolved via unique short names.)*
4. If `data.configDirty` is `true`, commit `.syspec.json` separately:
   ```bash
   git commit -m "chore(syspec): mark <specPath> aligned"
   ```
5. **Never run `git commit --amend`** on a commit already marked in `.syspec.json` — rewriting its SHA causes `COMMIT_ORPHANED`.
