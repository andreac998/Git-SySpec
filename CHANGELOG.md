# Changelog

All notable changes to `git-syspec` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
