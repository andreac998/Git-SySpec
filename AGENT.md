# Agent Instructions

<!-- syspec:start -->
## git-syspec Operational Protocol

This repository uses `git-syspec` to keep code synchronized with canonical specifications (`.syspec.json`).

1. **Task Start:** Always run `git syspec drift --json` before editing code. Do not silently mutate the pinned specification ref mid-task.
2. **Drift Handling & Cross-Session Anti-Loop:**
   - Read updated specifications when `SPEC_DRIFT` is reported.
   - Treat `CODE_SHIFTED`, `REVERTED_COMMIT`, and `UNMERGED_COMMIT` as heuristic/informational signals to evaluate, not automatic blockers.
   - Inspect `openProposals` in `drift --json` before opening a proposal so already-pending proposals are not duplicated across sessions.
   - Ask the developer for confirmation on structural anomalies (`SPEC_REMOVED`, `COMMIT_ORPHANED`, `REF_DIVERGED`, `FILTER_CHANGED`) or before running `git syspec propose`.
3. **Task Closure:**
   - Commit the code changes first (`<commit-sha>`) and verify that `git commit` was not blocked or altered by local hooks (`HOOK_INTERRUPTED` / `COMMIT_FAILED`).
   - Run `git syspec mark --spec <specPath> --commit <commit-sha> --stage --json`.
   - If `configDirty: true`, complete the commit of `.syspec.json`. Never run untracked `git commit --amend` on a marked commit.
<!-- syspec:end -->
