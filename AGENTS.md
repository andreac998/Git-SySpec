# AGENTS.md

Operational engineering rules for AI coding agents working in `Git-SySpec` (Go, MIT License).

## 1. Setup & Build Commands
- Local build: `go build -o git-syspec ./cmd/git-syspec` (`git-syspec.exe` on Windows)
- Install native Git subcommand (`git syspec`): `go install ./cmd/git-syspec`
- Static cross-compile: `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -ldflags "-s -w -X github.com/andreac998/Git-SySpec/internal/cli.Version=<ver>" ./cmd/git-syspec`
- Compatibility target: **Git >= 2.20** across Windows, Linux, and macOS (e.g., detect sparse-checkout via `git config --bool core.sparseCheckout`, set initial branch via `git symbolic-ref HEAD refs/heads/main`).

## 2. Testing, Verification & Retry Limits
- Fast unit tests: `go test -race -count=1 ./internal/...`
- Targeted integration test: `go test -v -run <TestName> ./test/integration/...`
- Full suite (required before release tags): `go test -race -count=1 ./...`
- **Test isolation:** Every test MUST operate exclusively in `t.TempDir()`. Never mutate or depend on the repository's own `.syspec.json` or `.git/syspec/cache/`.
- **Failure anti-loop limit:** If tests or builds fail, inspect the error output, fix the root cause, and retry **at most 2 times**. If still failing after 2 attempts, stop and ask the developer.

## 3. Architecture & Package Boundaries
Enforce a strict unidirectional dependency graph (no circular imports):
- `cmd/git-syspec` -> `internal/cli`
- `internal/cli` -> `internal/mcp`, `internal/viewer`, `internal/drift`, `internal/propose`, `internal/specs`, `internal/agentmd`, `internal/config`, `internal/lock`, `internal/gitx`, `internal/canon`, `internal/security`, `internal/errs`
- `internal/mcp` and `internal/viewer` -> domain packages (`internal/drift`, `internal/propose`, `internal/specs`, `internal/config`, ...); they never import `internal/cli`.
- `internal/drift`, `internal/propose`, `internal/specs`, `internal/agentmd` -> `internal/config`, `internal/lock`, `internal/canon`, `internal/gitx`, `internal/security`, `internal/errs`
- `internal/errs` and `internal/security` are leaf packages (never import higher layers).
- **Single Git execution boundary:** Never invoke `os/exec` for `git` outside `internal/gitx` (external PR CLIs `gh`/`glab` are confined to `internal/propose/pr`).

## 4. Hard Constraints & Code Quality
- **Dependencies:** Do not add external Go dependencies to `go.mod` without explicit developer approval (sole external dependency: `golang.org/x/text`).
- **CLI security:** Every Git subprocess MUST enforce `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=never`, `--` before pathspecs, and network timeouts. Validate all remote URLs (`security.ValidateRemoteURL`) and paths (`security.NormalizeSpecPath`) to block credentials and perimeter escapes (`PATH_OUT_OF_BOUNDS`). Never log plaintext credentials.
- **Strict `--json` contract:** With `--json`, `stdout` MUST contain exclusively valid JSON — including on `INVALID_ARGUMENT` or fatal errors. Route all diagnostics to `stderr`. Never `panic` on user input, I/O, or Git failures; always return structured `*errs.Error` codes from `internal/errs/codes.go`.
- **Atomic state & determinism:** Write `.syspec.json`, `AGENTS.md`, and proposal metadata exclusively via `lock.WriteFileAtomic` under PID+UTC lock files. Sort slices and keys deterministically in Unicode NFC POSIX form.
- **Cross-OS discipline:** Never hardcode `.exe` or `\` in cross-platform code or tests (branch on `runtime.GOOS == "windows"`).

## 5. Git Workflow, Commit Style & Change Size
- **Conventional Commits:** `<type>(<scope>): <imperative summary>` using `feat`, `fix`, `refactor`, `test`, `docs`, `ci`, `chore`, or `build` (English, imperative, <= 72 chars, no trailing period; add a body only to explain non-obvious *why*).
- **Atomic commits & bounded diffs:** One logical change per commit. Never mix unrelated refactors or mass formatting with feature/fix changes. Split large multi-layer tasks (> ~350 net lines) into cohesive, individually tested commits.
- **Separate code vs `.syspec.json` commits:** Commit code changes first (`<commit-sha>`), then run `git syspec mark` (which auto-commits `.syspec.json` in an isolated `chore(syspec): ...` commit; use `--stage` or `--no-commit` if you want to commit manually).
- **Forbidden Git actions:**
  - Never run `git commit --amend` on a commit already marked in `.syspec.json` (causes `COMMIT_ORPHANED`).
  - Never rewrite published history (`git push --force`, rebasing pushed `main`).
  - Never bypass local hooks with `--no-verify` (diagnose and fix `HOOK_INTERRUPTED` instead).
  - Never run destructive commands (`git reset --hard`, `git clean -fd`, `git checkout -- .`) without explicit user confirmation.
  - Check `git status` before committing and stage explicit paths (`git add <file>...`) rather than blind `git add -A` on dirty trees.

## 6. Release, Badges & Repo Presentation Hygiene
- **Keep README badges dynamic (zero drift):** The top-of-README badges in `README.md` are live endpoints backed by `.github/workflows/ci.yml` (`CI`), GitHub Releases `v*.*.*` (`Latest Release`), `LICENSE` (`MIT`), and `go.mod` (`Go Version`). Never replace them with hardcoded version strings. Update badge URLs only if repository owner/name, default branch (`main`), or workflow filename (`ci.yml`) changes.
- **Pre-release presentation check:**
  - If human CLI output (`internal/cli/human.go`) for `drift`, `mark`, or `propose` changes, update `assets/demo.svg` so the README demo stays faithful to the real CLI.
  - If positioning, tagline, or headline features change, update `assets/social-preview.svg`, regenerate `assets/social-preview.png` (`1280x640`, < 1 MB), and re-upload it in GitHub **Settings → General → Social preview**.
  - Keep GitHub **About** description/topics aligned with current capabilities, and keep `packaging/README.md` dry-run snippets parameterized (`$VER`) rather than hardcoded to an old tag.

<!-- syspec:start -->
## git-syspec Operational Protocol

This repository uses `git-syspec` to keep code synchronized with canonical specifications (`.syspec.json`).

1. **Task Start:** Run `git syspec drift --json` before editing code (remote hubs default to `this-repo` scope; pass `--all-repos` to view other repos). Do not silently mutate the pinned specification ref mid-task.
2. **Lifecycle, Drift Handling & Cross-Session Anti-Loop:**
   - Inspect `SPEC_DRIFT` or `UNKNOWN` specs with `git syspec diff` / `git syspec show <spec>` before implementing. Respect `targetRepos` and specs already in `BUILDING` status owned by another team member (claim work with `git syspec start <spec>`; it records `branch` and auto-commits `.syspec.json`).
   - Treat `CODE_SHIFTED`, `REVERTED_COMMIT`, and `UNMERGED_COMMIT` as heuristic/informational signals to evaluate, not automatic blockers.
   - Inspect `openProposals` in `drift --json` before proposing changes so pending proposals are never duplicated across sessions.
   - Ask the developer for confirmation on structural anomalies (`SPEC_REMOVED`, `COMMIT_ORPHANED`, `REF_DIVERGED`, `FILTER_CHANGED`; once a `SPEC_REMOVED` deletion is confirmed, clean it with `git syspec mark --remove <spec>` or `--remove-missing` instead of hand-editing `.syspec.json`) or before running `git syspec propose <spec> [file]` (supports piped stdin, auto-injects `repo:` YAML frontmatter on `--new` under `this-repo` scope, and `--create-pr` pushes automatically).
   - After spec PRs are merged, run `git syspec sync` to advance `resolvedCommit`, prune merged local proposal artifacts, and commit `.syspec.json` automatically.
3. **Task Closure:**
   - Commit code changes first and verify `git commit` was not blocked or altered by local hooks (`HOOK_INTERRUPTED` / `COMMIT_FAILED`).
   - Run `git syspec mark <spec> --json` (or bare `git syspec mark --json` to mark active `BUILDING` specs on the current branch; defaults to latest code commit, `--files-mode merge`, and auto-commits `.syspec.json` in an isolated commit; pass `--no-commit` or `--stage` to opt out).
   - Never run untracked `git commit --amend` on a marked commit.
<!-- syspec:end -->
