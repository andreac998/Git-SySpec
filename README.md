# `git-syspec` — Sync Your Spec Git

<!--
  Badges below are 100% dynamic and self-updating (requires a public GitHub repository):
  - CI status:      reads .github/workflows/ci.yml on branch `main`
  - Latest Release: reads latest GitHub Release (auto-published on `v*.*.*` tags)
  - License:        reads LICENSE on default branch
  - Go Version:     reads `go` directive in go.mod
  Never replace these with static/hardcoded values. Update URLs only if repo owner/name,
  workflow filename, or default branch changes.
-->
[![CI](https://github.com/andreac998/Git-SySpec/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/andreac998/Git-SySpec/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/andreac998/Git-SySpec?sort=semver&label=release&color=blue)](https://github.com/andreac998/Git-SySpec/releases/latest)
[![License: MIT](https://img.shields.io/github/license/andreac998/Git-SySpec?label=license&color=green)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/andreac998/Git-SySpec?logo=go&logoColor=white)](go.mod)

> **Specifications silently rot while code moves on — and AI coding agents build on stale requirements.**
> `git-syspec` is a zero-cloud, Git-native CLI extension (`git syspec`) and built-in MCP server that keeps canonical specifications cryptographically synchronized with one or more code repositories (`1:N`).

<p align="center">
  <img src="assets/demo.svg" alt="git-syspec workflow demo: detect SPEC_DRIFT, commit implementation, mark spec aligned, and verify zero drift" width="860" />
</p>

<p align="center">
  <a href="https://andreac998.github.io/Git-SySpec/"><strong>Website</strong></a> &nbsp;·&nbsp;
  <a href="docs/quickstart.md"><strong>5-Minute Quickstart</strong></a> &nbsp;·&nbsp;
  <a href="docs/how-it-works.md"><strong>How It Works (1:N)</strong></a> &nbsp;·&nbsp;
  <a href="examples/README.md"><strong>Verified Examples</strong></a> &nbsp;·&nbsp;
  <a href="docs/mcp.md"><strong>Native MCP Server</strong></a> &nbsp;·&nbsp;
  <a href="docs/ci-cd.md"><strong>CI/CD &amp; Hooks</strong></a>
</p>

---

## Why `git-syspec`

- **Zero-flag daily workflow & instant visibility:** Start locally with bare `git syspec init` or connect a `1:N` hub with `git syspec init <remote-url>` (auto-detecting default branch and `this-repo` scope). See at a glance which specs are `ALIGNED`, `BUILDING` (`git syspec start`), `UNKNOWN`, or `SPEC_DRIFT` — powered by an amortized Git `HistoryCache`.
- **Zero-checkout `1:N` inspection & offline Spec Viewer:** Read (`git syspec show <spec>`), diff all drifted specs (`git syspec diff`), or browse specs in your browser (`git syspec view` or standalone `git syspec view <remote-url>`) directly from the shared bare cache without cloning or checking out the specs repo.
- **Built for humans, CI, and every AI coding agent:** Colored TTY output, strict `--json`, `--format markdown|github` PR gates (`exit code 2`), multi-agent rules + native `SKILL.md` presets (`Antigravity`, `Pi`, `OMP`, `VS Code`, `Claude Code`, `Copilot`, `Cursor`, `Windsurf`, plus `--agent-preset auto` and non-destructive `--mcp` scaffolding), 1-command `npx skills add andreac998/Git-SySpec`, and a zero-dependency native MCP server (`git syspec mcp`).
- **Deterministic & secure by construction:** Cross-OS canonical streaming SHA-256 (`CRLF`/`LF`, UTF-8 BOM, Unicode NFC), atomic `.syspec.json` writes with PID+UTC locks, `GIT_TERMINAL_PROMPT=0`, and zero credentials in URLs.

## 5-Minute Quickstart

Try `git-syspec` offline in a fresh repository (full walkthrough with expected outputs and PowerShell notes in [docs/quickstart.md](docs/quickstart.md)):

```bash
# 1. Initialize an isolated embedded specs repository (.specs/) with zero flags
git syspec init

# 2. Add a specification in .specs/greeting.md and commit it inside .specs
printf '# Greeting\nPrint Hello, World!\n' > .specs/greeting.md
git -C .specs add greeting.md && git -C .specs commit -m "docs: add greeting spec"

# 3. Inspect status (UNKNOWN), claim work (BUILDING), implement, commit code, then mark aligned
git syspec drift
git syspec start greeting
# ... implement code & commit code first ...
git syspec mark

# 4. Verify zero drift (exit code 0) or browse specs in your browser
git syspec drift --fail-on-drift
git syspec view
```

## Installation

### Package Managers
- **Homebrew (macOS / Linux):** `brew install andreac998/tap/git-syspec`
- **npm (macOS / Linux / Windows):** `npm install -g git-syspec`
- **PyPI (`pip` / `uvx`):** `pip install git-syspec`
- **Go:** `go install github.com/andreac998/Git-SySpec/cmd/git-syspec@latest`

### Agent Skill (`skills.sh`)
- **Universal Agent Skill (Antigravity, Pi, OMP, VS Code, Claude Code, Cursor, Codex):** `npx skills add andreac998/Git-SySpec`
- **Or auto-detect & configure project rules + skills + MCP in one command:** `git syspec init --agent-preset auto --mcp`

### Prebuilt Static Binaries
Download archives for `linux`/`darwin`/`windows` (`amd64`/`arm64`) from [GitHub Releases](https://github.com/andreac998/Git-SySpec/releases), verify against `SHA256SUMS`, and place `git-syspec` (`git-syspec.exe` on Windows) on your `PATH`:

```bash
sha256sum -c SHA256SUMS --ignore-missing
git syspec version --json
git syspec doctor
```

*(If Git reports `git: 'syspec' is not a git command`, restart your terminal/IDE so the updated `PATH` is inherited. Run `git syspec completion <bash|zsh|fish|powershell>` for shell completions.)*

## Core Commands at a Glance

| Command | Purpose |
| :--- | :--- |
| `git syspec init [<url>\|<dir>]` | Initialize embedded `.specs/` (zero args) or remote `1:N` specs; `--agent-preset auto` & `--mcp` for agent rules/skills/MCP |
| `git syspec drift [<spec>...]` | List specs (`ALIGNED`, `BUILDING`, `UNKNOWN`, `SPEC_DRIFT`), alias `status`, positional filter, `--branch`, `--format markdown\|github` |
| `git syspec start <spec>` | Claim a spec as `BUILDING` (auto-commits `.syspec.json`; `--no-commit`/`--stage` opt-out) or release with `--cancel` |
| `git syspec show` / `diff` | Read canonical spec (`show <spec>` / `show <dir>/<file>`) or diff all drifted specs (`diff`) zero-checkout |
| `git syspec view [<spec>\|<url>]` | Open the built-in local offline read-only Spec Viewer (`127.0.0.1`, supports standalone `view <remote-url> [dir]`) |
| `git syspec mark [<spec>...]` | Bind specs (or active `BUILDING` specs) to latest code commit, or clean obsolete mappings with `--remove` / `--remove-missing` |
| `git syspec propose <spec> [file]` | Create an isolated spec proposal branch + `.patch` (supports piped stdin, `--new`, `--create-pr` auto-pushes) |
| `git syspec sync [<ref>]` / `prune` | Advance `resolvedCommit` (auto-prunes merged proposals & commits `.syspec.json`; `--no-prune`/`--no-commit` opt-out) |
| `git syspec doctor` | Diagnose Git version, PATH, `.syspec.json`, locks, agent markers, and remote access |
| `git syspec mcp [<repo-dir>]` | Start the built-in stdio JSON-RPC 2.0 MCP server (optional `--read-only`) |

Run `git syspec <command> --help` (or `--help --json`) for full flag documentation.

## Documentation Map

- **Getting Started:** [5-Minute Quickstart](docs/quickstart.md) · [Try It Now Template (`git-syspec-starter`)](https://github.com/andreac998/git-syspec-starter) · [Verified Examples Catalog](examples/README.md)
- **Architecture & Workflow:** [How It Works (`1:N` & Hashing)](docs/how-it-works.md) · [Greenfield & Brownfield Adoption Guide](docs/adoption-guide.md) · [Edge Cases Playbook](docs/edge-cases.md) · [Tool Comparisons](docs/comparisons.md)
- **AI Agents & MCP:** [Multi-Agent Presets Guide](docs/agents/README.md) · [Portable Agent Skill (`SKILL.md`)](skills/git-syspec/SKILL.md) · [Native MCP Server (`docs/mcp.md`)](docs/mcp.md)
- **CI/CD, Editor & Tooling:** [GitHub Action (`git-syspec-action@v1`)](https://github.com/andreac998/git-syspec-action) · [VS Code & Open VSX Extension (`git-syspec-vscode`)](https://github.com/andreac998/git-syspec-vscode) · [CI/CD & Local Hooks (`docs/ci-cd.md`)](docs/ci-cd.md) · [`.syspec.json` JSON Schema](schemas/syspec.v1.schema.json) · [`v1.x` Stability Promise](docs/stability.md) · [Packaging & Registries](packaging/README.md)

## Contributing, Security & License

- See [CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), [SECURITY.md](SECURITY.md), and [CHANGELOG.md](CHANGELOG.md).
- MIT License — `Copyright (c) 2026 Andrea Cozzolino`. See [LICENSE](LICENSE) for full text.

<!-- mcp-name: io.github.andreac998/git-syspec -->
