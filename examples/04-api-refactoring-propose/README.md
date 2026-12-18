# Example 04 — API Refactoring & Spec Proposal Workflow

Demonstrates proposing a specification clarification directly from a code repository using `git syspec propose`, observing `openProposals` for cross-session anti-loop continuity, merging upstream, and cleaning up automatically with `git syspec sync`.

## What It Demonstrates

1. Creating an isolated proposal branch + `.patch` with `git syspec propose <spec> <file> --push`.
2. Verifying `openProposals` in `git syspec drift --json` so no other agent or session duplicates the proposal.
3. Merging the proposal upstream and running `git syspec sync` to advance `resolvedCommit`, auto-prune merged local artifacts, and commit `.syspec.json`.
4. Re-marking aligned with `git syspec mark <spec>` (defaults to `--files-mode merge` and auto-commits `.syspec.json`).

## Run

```bash
bash examples/04-api-refactoring-propose/run.sh
```
