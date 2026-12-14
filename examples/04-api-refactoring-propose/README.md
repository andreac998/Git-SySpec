# Example 04 — API Refactoring & Spec Proposal Workflow

Demonstrates proposing a specification clarification directly from a code repository using `git syspec propose`, observing `openProposals` for cross-session anti-loop continuity, merging upstream, and cleaning up with `git syspec sync --prune`.

## What It Demonstrates

1. Creating an isolated proposal branch + `.patch` with `git syspec propose --content-file`.
2. Verifying `openProposals` in `git syspec drift --json` so no other agent or session duplicates the proposal.
3. Merging the proposal upstream and running `git syspec sync --prune` to advance `resolvedCommit` and clean local artifacts.
4. Re-marking aligned with `git syspec mark --files-mode merge --stage`.

## Run

```bash
bash examples/04-api-refactoring-propose/run.sh
```
