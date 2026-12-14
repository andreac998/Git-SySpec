# Example 03 — Monorepo Scoped Perimeters (`specRoots`, `watchedFiles`, `sharedFiles`)

Demonstrates high-precision `CODE_SHIFTED` heuristics inside a multi-team monorepo without cross-team noise.

## What It Demonstrates

1. Independent specifications per domain (`specs/billing.md` and `specs/auth.md`) discovered via `specs/**/*.md`.
2. Per-spec `--watch` patterns (`services/billing/**`, `services/auth/**`).
3. Global `--shared-files` (`go.mod,README.md`) so shared manifest edits never trigger false-positive `CODE_SHIFTED` warnings.

## Run

```bash
bash examples/03-monorepo-scoped/run.sh
```
