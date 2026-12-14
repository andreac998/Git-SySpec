# `git-syspec` Examples Catalog

Four progressive, self-contained scenarios verified automatically in CI on Linux and Windows. Every example executes inside an isolated temporary directory and never mutates the `Git-SySpec` repository itself.

| # | Scenario | Mode | Complexity | Key Concepts Demonstrated |
| :--- | :--- | :--- | :--- | :--- |
| 01 | [Embedded Quickstart](01-embedded-quickstart/README.md) | `embedded` → `remote` | Beginner | `init`, `drift`, `start` (`BUILDING`), `mark`, `SPEC_DRIFT`, zero-loss migration to `remote` |
| 02 | [Remote `1:N` Topology](02-remote-1-to-n/README.md) | `remote` | Intermediate | Shared bare `specs-repo` driving `service-api/` and `client-web/` at independent release cadences |
| 03 | [Monorepo Scoped Perimeters](03-monorepo-scoped/README.md) | `embedded` | Intermediate | Glob `specRoots`, per-spec `watchedFiles` (`--watch`), `sharedFiles` (`go.mod`, `README.md`) for noise-free `CODE_SHIFTED` |
| 04 | [API Refactoring & Proposal Workflow](04-api-refactoring-propose/README.md) | `remote` | Advanced | `propose --content-file`, `openProposals` cross-session anti-loop, upstream merge, `sync --prune`, `mark --files-mode merge` |

## Prerequisites

- `git` >= 2.20
- `git-syspec` installed on your `PATH` (`git syspec version --json`)

Run any scenario on Linux/macOS/Git Bash via `bash examples/<NN>-<slug>/run.sh`, or verify all four cross-platform via:

```bash
go test -v -count=1 -run TestSpec15ExamplesCatalog ./test/integration/...
```
