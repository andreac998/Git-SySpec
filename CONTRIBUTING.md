# Contributing to `git-syspec`

Thank you for your interest in contributing to `git-syspec`! This guide covers local setup, architectural invariants, testing rules, and how to find your first issue.

## 1. Local Setup & Build

Prerequisites: **Go 1.26+** and **Git >= 2.20** (Windows, Linux, or macOS).

```bash
# Build local binary
go build -o git-syspec ./cmd/git-syspec

# Install as native Git subcommand (`git syspec`)
go install ./cmd/git-syspec

# Verify installation
git syspec version --json
```

## 2. Running Tests

```bash
# Fast unit tests
go test -race -count=1 ./internal/...

# Targeted integration test
go test -v -count=1 -run TestName ./test/integration/...

# Full test suite (required before opening a PR)
go test -race -count=1 ./...
```

**Test isolation rule:** Every test MUST operate exclusively in `t.TempDir()`. Never mutate or depend on the repository's own `.syspec.json` or `.git/syspec/cache/`.

## 3. Architectural & Quality Invariants

- **Zero unplanned external dependencies:** Do not add external modules to `go.mod` without prior maintainer discussion (`golang.org/x/text` is the sole external dependency).
- **Strict package DAG (no circular imports):**
  - `cmd/git-syspec` -> `internal/cli`
  - `internal/cli` -> `internal/mcp`, `internal/drift`, `internal/propose`, `internal/specs`, `internal/agentmd`, `internal/config`, `internal/lock`, `internal/gitx`, `internal/canon`, `internal/security`, `internal/errs`
  - `internal/mcp` -> domain packages (never imports `internal/cli`)
  - `internal/errs` and `internal/security` are leaf packages.
- **Single Git execution boundary:** All `git` subprocess calls live exclusively in `internal/gitx` (with `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=never`, `--` before pathspecs, and network timeouts). External PR CLIs (`gh`/`glab`) live in `internal/propose/pr`.
- **Strict `--json` contract:** With `--json` (or `--format json`), `stdout` MUST contain exclusively valid JSON — including on argument or fatal errors. Route diagnostics to `stderr`. Never `panic` on user input, I/O, or Git failures.
- **Cross-OS discipline:** Never hardcode `.exe` or `\` in cross-platform code or tests (branch on `runtime.GOOS == "windows"`).

## 4. Git Workflow & Commit Conventions

- **Conventional Commits:** `<type>(<scope>): <imperative summary>` (`feat`, `fix`, `refactor`, `test`, `docs`, `ci`, `chore`, `build`), <= 72 chars, imperative English, no trailing period.
- **Atomic commits:** One logical change per commit; keep PRs focused and well-tested.
- **Separate code vs `.syspec.json` commits:** Commit code changes first, then mark affected specs with `git syspec mark <spec>` (or bare `git syspec mark` for active `BUILDING` specs), which auto-commits `.syspec.json` in an isolated `chore(syspec): ...` commit (pass `--stage` or `--no-commit` to opt out). Never `git commit --amend` a commit already marked in `.syspec.json`.
- Review [AGENTS.md](AGENTS.md) for the full operational protocol used by both human and AI contributors.

## 5. Finding a Good First Issue

We use clear labels to help newcomers locate well-scoped tasks:

- `good first issue` — self-contained task with clear acceptance criteria and minimal cross-package footprint
- `help wanted` — community contributions explicitly welcomed
- `docs` — documentation, diagrams, quickstart, or examples
- `area/cli` — CLI flags, output formatting, help, completions
- `area/ci` — GitHub Actions, GitLab CI, pre-commit hooks, packaging

### Starter Contribution Ideas (`v1.0+`)
1. Add shell completion flag coverage tests across bash/zsh/fish/powershell (`area/cli`, `good first issue`).
2. Add additional edge-case unit tests in `internal/canon` for Unicode NFC/NFD edge cases and CRLF chunk boundaries (`good first issue`).
3. Improve `git syspec doctor` remediation hints for common Windows/macOS `PATH` issues (`area/cli`, `good first issue`).
4. Add a new CI recipe (e.g. CircleCI or Buildkite) to `docs/ci-cd.md` (`docs`, `area/ci`, `good first issue`).
5. Add a multi-language scenario to `examples/` verified in CI (`docs`, `help wanted`).
