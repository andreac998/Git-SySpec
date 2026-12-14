# Example 01 — Embedded Quickstart & Migration to Remote

Demonstrates the complete single-repository workflow starting in `embedded` mode and graduating cleanly to `remote` mode without losing mappings or history.

## What It Demonstrates

1. `git syspec init --mode embedded --embedded-dir .specs --specs "specs/**/*.md"`
2. Discovering a new spec (`UNKNOWN`), claiming work with `git syspec start` (`BUILDING`), committing code, and marking `ALIGNED`.
3. Editing the spec to trigger `SPEC_DRIFT` (`exit code 2`), inspecting with `git syspec diff`, updating code, and realigning.
4. Migrating to a bare remote specs repository (`git syspec init --mode remote ...`) while preserving all mappings and history.

## Run

```bash
bash examples/01-embedded-quickstart/run.sh
```
