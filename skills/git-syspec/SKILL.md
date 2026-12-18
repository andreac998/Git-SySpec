---
name: git-syspec
description: Synchronize code with canonical Git-tracked specifications (.syspec.json) using git-syspec drift, show, diff, start, mark, propose, and sync with cross-session anti-loop guards.
---

<!-- syspec:start -->
# `git-syspec` Agent Skill

Use this skill whenever a repository contains a `.syspec.json` file or the user asks to check specification drift, implement a specification, claim work in progress, or propose a specification change.

## 1. Task Start (Mandatory Read-Only Inspection)

1. Run:
   ```bash
   git syspec drift --json
   ```
   *(Fresh remote hubs default to `"repoScope": "this-repo"` so unmapped specs targeting only other repositories are skipped automatically; pass `--all-repos` to inspect all repos, `--branch <name>` to filter by branch, or `git syspec drift <spec>` for a single spec.)*
   - Never silently mutate the pinned specification ref (`pinnedRef` / `resolvedCommit`) mid-task.
2. Interpret each entry in `data.specs`:
   - **`SPEC_DRIFT`**: An already-implemented specification changed upstream. Inspect exact changes with `git syspec diff --json` (or `git syspec diff <spec> --json`) and `git syspec show <spec> --json`.
   - **`UNKNOWN`**: A discovered specification has no mapped implementation yet. Read it via `git syspec show <spec> --json` (or `git syspec show <dir>/<file> --json` for directory specs).
   - **`BUILDING`**: Another team member or agent is actively implementing the specification (see `building.assignee`, `building.branch`, `building.note`). Do not duplicate their work; coordinate with the developer first.
   - **`CODE_SHIFTED`, `REVERTED_COMMIT`, `UNMERGED_COMMIT`**: Heuristic/informational signals — evaluate them carefully, do not treat them as automatic hard blockers.
3. Optional team coordination: when starting implementation of an `UNKNOWN` or `SPEC_DRIFT` specification in a shared repo, claim it with:
   ```bash
   git syspec start <specPath> --json
   ```
   *(Automatically records the current branch and commits `.syspec.json` in an isolated commit while respecting Git hooks; pass `--stage` or `--no-commit` to opt out.)*

## 2. Cross-Session Anti-Loop Guards

- **Check `openProposals` before proposing:** Always inspect `data.openProposals` from `git syspec drift --json` so you never create duplicate proposal branches or PRs across sessions.
- **Retry cap on test failures:** If tests or builds fail, inspect the error output, fix the root cause, and retry **at most 2 times**. If still failing, stop and ask the developer.
- **Never bypass Git hooks:** Never pass `--no-verify`. If a hook blocks or modifies a commit (`HOOK_INTERRUPTED` / `COMMIT_FAILED`), diagnose and fix the underlying issue.

## 3. Human-in-the-Loop Confirmation Gates

Always stop and ask the developer for explicit confirmation before:
1. Acting on structural anomalies: `SPEC_REMOVED` (once confirmed intentional, remove obsolete mappings cleanly via `git syspec mark --remove <spec>` or `git syspec mark --remove-missing` rather than hand-editing `.syspec.json`), `COMMIT_ORPHANED`, `REF_DIVERGED`, `FILTER_CHANGED`, `CASE_MISMATCH`.
2. Running `git syspec propose <spec> [file]` — especially with `--new`, `--push`, or `--create-pr` (`--create-pr` automatically pushes the proposal branch). Piped stdin is detected automatically; on `--new` under `this-repo` scope, canonical `repo:` YAML frontmatter is injected automatically (pass `--all-repos` for shared specs or `--repo <url>` for explicit targets).
3. Running `git syspec sync --allow-diverged` or switching refs (`git syspec sync <ref>`).

After specification PRs are merged upstream, advance `resolvedCommit`, prune merged local proposal artifacts, and commit `.syspec.json` in one step:
```bash
git syspec sync --json
```
*(Pass `--no-prune` or `--no-commit` to opt out of automatic pruning or committing.)*

## 4. Task Closure (Strict Commit Separation)

1. Run the project's test suite and verify all checks pass.
2. Commit **code changes first** (never mix `.syspec.json` into the code commit):
   ```bash
   git add <code-files>
   git commit -m "<type>(<scope>): <imperative summary>"
   ```
3. Bind the specification(s) to the new code commit and auto-commit `.syspec.json` in a dedicated commit (respecting Git hooks):
   ```bash
   git syspec mark <specPath> --json
   ```
   *(Or run bare `git syspec mark --json` to mark all active `BUILDING` specs on the current branch. Defaults to the latest code commit, `--files-mode merge`, records `branch` and `history`, and stores `specCommitSha` for O(1) future diffs. Pass `--no-commit` or `--stage` if committing `.syspec.json` manually.)*
4. If `data.configDirty` is `true`, commit `.syspec.json` separately:
   ```bash
   git commit -m "chore(syspec): mark <specPath> aligned"
   ```
5. **Never run `git commit --amend`** on a commit already marked in `.syspec.json` — rewriting its SHA causes `COMMIT_ORPHANED`.
<!-- syspec:end -->
