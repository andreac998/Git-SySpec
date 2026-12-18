# Changelog

All notable changes to `git-syspec` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.1] - 2026-12-18

### Changed
- **Packaging:** Add official MCP Registry ownership markers (`mcpName` in npm `package.json`, `mcp-name` comment in PyPI README), root `server.json` manifest, and CI packaging dry-run guardrails.

## [1.0.0] - 2026-12-18

First stable **`v1.0.0`** release with a formal `v1.x` compatibility guarantee ([`docs/stability.md`](docs/stability.md)).

### Added
- **Clean `SPEC_REMOVED` Lifecycle (`git syspec mark --remove` & `--remove-missing`):** Remove explicit obsolete mappings (resolving by path, SHA-256 prefix, or short name even after the spec file is deleted) or clean every `SPEC_REMOVED` entry in one atomic, idempotent command with auto-commit (`--no-commit`/`--stage` opt-out) and full MCP parity (`syspec_mark` `remove` / `removeMissing`).
- **Automatic `$schema` Injection on Fresh `init`:** Freshly initialized `.syspec.json` files automatically include `"$schema": "https://raw.githubusercontent.com/andreac998/Git-SySpec/main/schemas/syspec.v1.schema.json"` for out-of-the-box editor autocomplete and validation.
- **Formal `v1.x` Stability & Compatibility Promise (`docs/stability.md`) & Golden Contract Tests:** Added `TestSpec24` freezing canonical SHA-256 golden vectors, bidirectional reflection between Go config structs and `schemas/syspec.v1.schema.json`, `--json` Envelope exit codes (`0`/`1`/`2`), and `mark --remove` / `--remove-missing` end-to-end flows.
- **Expanded CI Matrix & Static Analysis:** Added `macos-latest` (`[ubuntu-latest, macos-latest, windows-latest]`) and `go vet ./...` to `.github/workflows/ci.yml`.
- **CLI Ergonomics & Completion Parity:** Added `-v` / `-V` version aliases, `git syspec help status` alias support, and per-command flag completions across `bash`, `zsh`, `fish`, and `powershell`.

### Fixed
- **Spec Viewer `repoScope: "this-repo"` Startup Parity:** Aligned `loadFastOverview` with `loadOverview` / `drift.Analyze` so unmapped specs targeting other repos are skipped immediately on initial load (eliminating `1:N` startup flicker) and exposed `repoScope` / `skippedOtherRepos` in `/api/overview`.
- **Release Workflow Artifact Alignment:** Aligned `actions/download-artifact@v7` with `actions/upload-artifact@v7` across all opt-in publish jobs (`publish-npm`, `publish-pypi`, `publish-homebrew`).

### Changed
- Refreshed `assets/social-preview.svg` and `assets/social-preview.png` (`1280×640`), `SECURITY.md`, `CONTRIBUTING.md`, `docs/comparisons.md`, `docs/edge-cases.md`, `docs/quickstart.md`, `skills/git-syspec/SKILL.md`, `site/index.html`, and npm/PyPI discovery keywords for `v1.0.0`.

## [0.10.0] - 2026-12-18

### Added
- **First-Class Multi-Agent Presets + Native `SKILL.md` Installation:** Added `--agent-preset` targets for **Google Antigravity** (`antigravity` / alias `agy` → `.agents/rules/git-syspec.md` + `.agents/skills/git-syspec/SKILL.md`), **Pi** (`pi` → `AGENTS.md` + `.pi/skills/git-syspec/SKILL.md`), **OMP / `oh-my-pi`** (`omp` → `.omp/rules/git-syspec.md` + `.omp/skills/git-syspec/SKILL.md`), **Visual Studio Code** (`vscode` → `.github/copilot-instructions.md` + `.github/skills/git-syspec/SKILL.md`), and upgraded `claude`, `copilot`, `cursor`, `windsurf`, and `aaif` presets to install their native `SKILL.md` files atomically with `<!-- syspec:start -->` / `<!-- syspec:end -->` markers (verified byte-for-byte against `skills/git-syspec/SKILL.md` via anti-drift unit test).
- **Auto-Detect Agent Preset (`--agent-preset auto`):** Inspects existing repository directories (`.agents/`, `.agent/`, `.pi/`, `.omp/`, `.vscode/`, `.github/`, `.claude/`, `CLAUDE.md`, `.cursor/`, `.windsurf/`) read-only and configures only the matching tools without cluttering the repo.
- **Non-Destructive MCP Config Scaffolding (`git syspec init --mcp`):** Creates or safely merges `"git-syspec"` into tool-specific project MCP configs (`.vscode/mcp.json` using `"servers"` + `"type": "stdio"`, `.omp/mcp.json`, `.mcp.json`, `.cursor/mcp.json`) while preserving existing servers and failing closed on malformed JSON.
- **Silent `git syspec status` Alias & Guided `Next:` Tips:** `git syspec status` transparently aliases `git syspec drift`, and `git syspec init` displays concise contextual `Next:` onboarding steps in human TTY output.
- **Dedicated Agent Guides & Updated 8-Language Landing Page:** Added `docs/agents/antigravity.md`, `docs/agents/pi.md`, `docs/agents/omp.md`, and `docs/agents/vscode.md`; refreshed `README.md`, `docs/agents/README.md`, `docs/mcp.md`, and `site/` (`index.html`, `styles.css`, all 8 languages in `i18n.js`) highlighting `npx skills add andreac998/Git-SySpec` and `--agent-preset auto --mcp`.

### Changed
- **100% Zero-Flag Demos & Cleaned Residual CLI Hints:** Removed `--fetch` and `--fail-on-drift` from `assets/demo.svg` and `site/app.js`, and updated remaining legacy flag hints in Markdown PR reports (`formats.go`), `doctor` remediation messages, and remote `propose` errors.

## [0.9.0] - 2026-12-18

### Added
- **Zero-Flag Onboarding (`init` & `view`):**
  - Bare `git syspec init` now initializes an isolated embedded `.specs/` repository out of the box (matching the landing page CTA).
  - Positional `git syspec init <remote-url | embedded-dir>` infers `remote` vs `embedded` mode automatically and auto-detects the remote default branch (`main`, `master`, custom) when `--ref` is omitted.
  - Positional `git syspec view <remote-url> [dir...]` launches the standalone offline Spec Viewer without `--remote` or `--dir`.
- **Zero-Flag Daily Inspection & Workflows (`diff`, `drift`, `show`, `mark`, `sync`, `propose`, `mcp`):**
  - Bare `git syspec diff` (and MCP `syspec_diff` without `spec`) diffs all specifications currently in `SPEC_DRIFT` in one pass.
  - Bare `git syspec mark` (and MCP `syspec_mark` without `spec`) automatically marks active `BUILDING` specifications on the current branch.
  - Positional filters & arguments: `git syspec drift <spec>...`, `git syspec show <spec> [file]` and direct `git syspec show <dirSpec>/<relFile>`, `git syspec sync <ref>`, `git syspec propose <spec> [file]` (auto-detecting `.patch`/`.diff` and `-` for stdin), and `git syspec mcp [repo-dir]`.
  - Implicit piped `stdin` detection in `git syspec propose <spec>` without requiring `--stdin` (safe on interactive TTYs and empty EOF).
  - Automatic `repo:` YAML frontmatter injection on `git syspec propose --new` under `repoScope: "this-repo"` (with `--all-repos` opt-out).
- **Progressive-Disclosure `--help`:** Subcommand help now organizes output into `Usage`, `Examples`, `Options`, `Advanced / Compatibility Options`, and `Global Options` while keeping `--help --json` schema backward-compatible.

### Changed
- **Auto-Commit `.syspec.json` by Default (`start`, `mark`, `sync` & MCP parity):** Updating `.syspec.json` now creates an isolated `chore(syspec): ...` commit automatically (respecting Git hooks, skipped on unborn `HEAD`); pass `--no-commit` or `--stage` to opt out (`--commit-config` remains a backward-compatible alias). Default `HEAD` resolution in `mark` automatically skips trailing `.syspec.json`-only config commits so sequential marks bind the real code commit.
- **Auto-Prune Merged Proposals on `sync`:** `git syspec sync` (and MCP `syspec_sync`) now prunes already-merged local proposal artifacts by default; pass `--no-prune` to opt out (`--prune` remains a backward-compatible alias).
- **Default `repoScope: "this-repo"` on Fresh Remote `init`:** Fresh remote initializations default to `repoScope: "this-repo"` (identical to `"all"` in `1:1` repos and zero-flag in `1:N` hubs; pass `--all-repos` to opt out). Existing `.syspec.json` files without `repoScope` remain unchanged.

### Fixed
- Fixed `git syspec propose --create-pr` (and MCP `syspec_propose` with `createPr: true`) to automatically push the proposal branch as documented, removing the need to pass `--push --create-pr`.

## [0.8.0] - 2026-12-16

### Added
- **1:N Repository Scope Filtering (`repoScope`):** Opt-in `"repoScope": "this-repo"` in `.syspec.json` (plus per-command `--this-repo` / `--all-repos` overrides on `drift`, `--this-repo` / `--repo-scope` on `init`, and `thisRepo` / `allRepos` on MCP `syspec_drift`). Unmapped specifications whose canonical YAML frontmatter (`repo:`/`repos:`) targets only other repositories are skipped (`skippedOtherRepos`) instead of failing `--fail-on-unknown` CI gates.
- **Branch Display Filter (`--branch`):** Filter `git syspec drift` (and MCP `syspec_drift`) output by implementation or `BUILDING` branch name.
- **Zero-Glob Directory Onboarding (`init --dir`):** Repeatable `--dir <dir>` flag on `git syspec init` translates cleanly to `<dir>/**/*` without hand-writing glob expressions.
- **Zero-Tempfile Stdin Proposals & Canonical Frontmatter Injection (`propose`):** `git syspec propose --stdin` (or `--content-file -`) reads proposed spec content directly from `stdin`, while `--this-repo` and repeatable `--repo <url>` validate canonical URLs (blocking credentials) and auto-inject `repo:`/`repos:` YAML frontmatter on `--new`.
- **MCP Parity:** Added `thisRepo`, `allRepos`, and `branch` to `syspec_drift`; `commitConfig` to `syspec_start` and `syspec_sync`; `repos`, `thisRepo`, and direct in-memory `content` (eliminating temp files) to `syspec_propose`.

### Changed
- **~12x Faster `git syspec drift` (`HistoryCache`):** Amortized Git history reachability, post-commit modified file scans, and inverse `patch-id --stable` revert detection across all specs in a single analysis pass (~32s → ~2.5s on Windows across 21 specs).
- **Safe Default `--files-mode merge` on `mark`:** Unified `git syspec mark` default `--files-mode` from `"replace"` to `"merge"` (matching MCP and docs) and consolidated `MarkSpec` onto `MarkSpecsBatch`.
- **Updated Managed `AGENTS.md` & Preset Blocks:** Refreshed `DefaultBlock()` and `AdapterBlock()` to document `--this-repo`, `targetRepos`, `branch`, `--commit-config`, `--stdin`, and the `merge` default.

### Fixed
- Fixed inverse `patch-id --stable` computation in `git diff-tree -p -R` / `git log -p -R` by passing `--no-prefix` so swapped `a/`/`b/` diff headers produce matching patch IDs for revert detection.

## [0.7.1] - 2026-12-16

### Changed
- Upgraded `golang.org/x/text` from `v0.21.0` to `v0.45.0` and Go module directive to `go 1.26.0` (#4).
- Upgraded GitHub Actions workflow dependencies: `actions/checkout@v7` (#6), `actions/setup-go@v7` (#3), `actions/setup-node@v7` (#1), `actions/upload-artifact@v7` (#5), and `goreleaser/goreleaser-action@v7` (#2).

## [0.7.0] - 2026-12-16

### Added
- **Built-in local offline Spec Viewer (`git syspec view`):** Zero-dependency `127.0.0.1` read-only browser viewer with sub-second startup, live Markdown rendering (auto-hiding YAML frontmatter), directory spec browsing, unified diff tab, implementation history, repo identity card, and dynamic filters by status, canonical target repository URL, branch, folder, and signals. Supports standalone remote browsing (`--remote <url> --ref <ref> --dir <dir>`) with default root meta-file exclusions.
- **Implementation branch tracking:** `git syspec mark` automatically records the current Git branch (overrideable via `--branch`) in `.syspec.json` mappings and `history[]`, exposed across `drift` (human, JSON, Markdown), JSON Schema (`schemas/syspec.v1.schema.json`), Viewer, and MCP (`syspec_mark` / `syspec_drift`).
- **Canonical target repository URLs in spec YAML frontmatter:** Specifications can declare `repo:` or `repos:` (canonical HTTPS/SSH URLs normalized without credentials) in YAML frontmatter, surfaced in `drift --json`, MCP, and `git syspec view` for clean `1:N` repository filtering.
- **CLI workflow ergonomics (100% backward-compatible):**
  - Positional `<spec>` arguments accepted in `show`, `diff`, `start`, `mark`, `propose`, and `view`.
  - Fail-closed short-name spec resolution (exact path → SHA-256 → unique suffix → unique stem; rejects ambiguity with `AMBIGUOUS_SPEC`).
  - `mark` defaults `--commit` to `HEAD`, supports multi-spec marking and `--all-building`, and `--commit-config` on `mark`/`start`/`sync` commits `.syspec.json` in a dedicated commit while respecting Git hooks.
  - `show --file <relPath>` reads individual files inside `kind: "directory"` specifications; `init` auto-detects `baseBranch` on fresh repositories.
- **GitHub Pages landing page (`site/`):** Dark-mode interactive landing page with 8-language i18n switcher (`en`, `it`, `fr`, `de`, `es`, `ru`, `zh`, `ja`) and automated Pages deploy workflow.

## [0.6.0] - 2026-12-14

### Added
- **Glob auto-discovery in `specs.specRoots`** (`specs/*.md`, `specs/**/*.md`) across both `remote` and `embedded` modes without changing `filterFingerprint` or triggering `FILTER_CHANGED`.
- **Lifecycle states `UNKNOWN` and `BUILDING`** in `git syspec drift`, collaborative `git syspec start` (`--assignee`, `--branch`, `--note`, `--force`, `--cancel`, `--stage`), `--fail-on-unknown`, and `--status` display filtering.
- **CLI inspection & DX commands:** `git syspec show`, `git syspec diff` (O(1) `specCommitSha` + bounded history walk fallback), `git syspec doctor`, `git syspec completion <bash|zsh|fish|powershell>`, per-subcommand `--help`/`-h` and `help <cmd>`, and `drift --format <human|json|markdown|github>`.
- **Official JSON Schema** for `.syspec.json` at `schemas/syspec.v1.schema.json` with optional `$schema` property support.
- **Multi-agent presets & portable skill:** `git syspec init --agent-preset <aaif|claude|copilot|cursor|windsurf|all>`, multi-file marker verification (`agentFiles`), `skills/git-syspec/SKILL.md`, and `docs/agents/` guides.
- **Native built-in MCP server (`git syspec mcp`)** over `stdio` JSON-RPC 2.0 in pure Go stdlib (`--repo`, `--read-only`, tools, resources, prompts) and `docs/mcp.md`.
- **Community Health Pack & 5-Minute Quickstart:** `docs/quickstart.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, GitHub Issue/PR templates, Dependabot config, CI/CD recipes (`docs/ci-cd.md`, `.pre-commit-hooks.yaml`), verified `examples/`, and human-first documentation.

## [0.5.3] - 2026-12-14

### Fixed
- Registry packaging and release workflow hardening across npm, PyPI, and Homebrew targets.

## [0.5.0] - 2026-12-14

### Added
- `AGENTS.md` (AAIF standard) primary resolution with legacy `AGENT.md` fallback, `--agent-file`, and `--template standard` support (`specs/10-v05-agents-md-guidelines.md`).

## [0.4.0] - 2026-12-14

### Added
- `git syspec sync` (`--ref`, `--stage`, `--prune`, `--allow-diverged`) and `git syspec prune` (`--dry-run`, `--all`).
- `--files-mode merge|replace`, `--watch`, per-spec `sharedFiles` with `!negation`, and `--strict-heuristics`.
- Automated publishing generators for npm, PyPI wheels, and Homebrew formula.

## [0.3.0] - 2026-12-14

### Added
- Static cross-compiled GitHub Releases (`linux`/`darwin`/`windows` × `amd64`/`arm64`) with `SHA256SUMS`, GoReleaser, and CI packaging dry-run.

## [0.2.0] - 2026-12-14

### Added
- Colored human-readable CLI output respecting `NO_COLOR`, `propose --new --push --create-pr` with `gh`/`glab` integration, and graceful degradation on auth/push/PR CLI failures.

## [0.1.0] - 2026-12-14

### Added
- Initial release: `init`, `drift`, `mark`, `propose`, `version`, `help`; dual `remote`/`embedded` specs modes; O(1) streaming canonical SHA-256 hashing; atomic `.syspec.json` storage with PID+UTC locking; and strict `--json` CLI contract.
