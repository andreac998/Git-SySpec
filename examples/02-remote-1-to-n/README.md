# Example 02 — Remote `1:N` Topology

Demonstrates a single canonical remote `specs-repo` shared by two independent code repositories (`service-api/` and `client-web/`).

## What It Demonstrates

1. One shared `specs/orders-api.md` pinned by both `service-api` and `client-web`.
2. Updating `specs/orders-api.md` upstream triggers independent `SPEC_DRIFT` in both repositories after `git syspec sync`.
3. Each repository implements, tests, commits, and runs `git syspec mark` on its own schedule without coupling their release lifecycles.

## Run

```bash
bash examples/02-remote-1-to-n/run.sh
```
