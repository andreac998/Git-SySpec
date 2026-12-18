# Example 01 — Embedded Quickstart & Migration to Remote

Demonstrates the complete single-repository workflow starting in `embedded` mode and graduating cleanly to `remote` mode without losing mappings or history.

## What It Demonstrates

1. `git syspec init` (zero flags — initializes embedded `.specs/` and `AGENTS.md`).
2. Discovering a new spec (`UNKNOWN`), claiming work with `git syspec start greeting` (`BUILDING`), committing code, and marking `ALIGNED` with bare `git syspec mark`.
3. Editing the spec to trigger `SPEC_DRIFT` (`exit code 2`), inspecting with `git syspec diff`, updating code, and realigning.
4. Migrating to a bare remote specs repository (`git syspec init <remote-url>`) while preserving all mappings and history.

## Run

```bash
bash examples/01-embedded-quickstart/run.sh
```
