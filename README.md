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

- **Instant visibility over every spec:** Auto-discover specs via `--dir specs` or globs (`specs/**/*.md`), filter `1:N` multi-repo hubs with `--this-repo` (`repoScope: "this-repo"`), and see at a glance which specs are `ALIGNED`, `BUILDING` (claimed via `git syspec start`), `UNKNOWN`, or `SPEC_DRIFT` — powered by an amortized Git `HistoryCache`.
- **Zero-checkout `1:N` inspection & offline Spec Viewer:** Read (`git syspec show`), diff (`git syspec diff`), or browse specs in your browser (`git syspec view`, 100% local `127.0.0.1`, read-only, zero dependencies) directly from the shared bare cache without cloning or checking out the specs repo.
- **Built for humans, CI, and AI agents:** Colored TTY output, strict `--json`, `--format markdown|github` PR gates (`exit code 2`), multi-agent presets (`AGENTS.md`, `CLAUDE.md`, Copilot, Cursor, Windsurf), portable [SKILL.md](skills/git-syspec/SKILL.md), and a zero-dependency native MCP server (`git syspec mcp`).
- **Deterministic & secure by construction:** Cross-OS canonical streaming SHA-256 (`CRLF`/`LF`, UTF-8 BOM, Unicode NFC), atomic `.syspec.json` writes with PID+UTC locks, `GIT_TERMINAL_PROMPT=0`, and zero credentials in URLs.

## 5-Minute Quickstart

Try `git-syspec` offline in a fresh repository (full walkthrough with expected outputs and PowerShell notes in [docs/quickstart.md](docs/quickstart.md)):

```bash
# 1. Initialize an isolated embedded specs repository (zero-glob --dir or glob --specs)
git syspec init --mode embedded --embedded-dir .specs --dir specs

# 2. Add a specification in .specs/specs/greeting.md and commit it inside .specs
mkdir -p .specs/specs && printf '# Greeting\nPrint Hello, World!\n' > .specs/specs/greeting.md
git -C .specs add specs/greeting.md && git -C .specs commit -m "docs: add greeting spec"

# 3. Inspect status (UNKNOWN), optionally browse in Spec Viewer or claim work (BUILDING), implement, commit code, then mark aligned
git syspec drift
git syspec start greeting --commit-config
# ... implement code & commit code first ...
git syspec mark greeting --commit-config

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
| `git syspec init` | Configure `remote`/`embedded` specs, `--dir` / glob `specRoots`, `--this-repo` scope, and `--agent-preset` files |
| `git syspec drift` | List specs (`ALIGNED`, `BUILDING`, `UNKNOWN`, `SPEC_DRIFT`), `--this-repo`/`--all-repos`, `--branch`, `--format markdown\|github` |
| `git syspec start` | Claim a spec as `BUILDING` (`--assignee`, `--branch`, `--note`, `--commit-config`) or release with `--cancel` |
| `git syspec show` / `diff` | Read canonical spec content (`--file` for dir specs) or unified diff against the marked revision zero-checkout |
| `git syspec view` | Open the built-in local offline read-only Spec Viewer (`127.0.0.1`, supports standalone `--remote <url> --dir <dir>`) |
| `git syspec mark` | Bind one or more specs (`--all-building`, default `HEAD` & `--files-mode merge`, auto-tracked `branch`, `--commit-config`) |
| `git syspec propose` | Create an isolated spec proposal branch + `.patch` (`--new`, `--stdin`, `--this-repo`/`--repo`, `--push`, `--create-pr`) |
| `git syspec sync` / `prune` | Advance `resolvedCommit` and clean up merged local proposal artifacts |
| `git syspec doctor` | Diagnose Git version, PATH, `.syspec.json`, locks, agent markers, and remote access |
| `git syspec mcp` | Start the built-in stdio JSON-RPC 2.0 MCP server (`--repo`, `--read-only`) |

Run `git syspec <command> --help` (or `--help --json`) for full flag documentation.

## Documentation Map

- **Getting Started:** [5-Minute Quickstart](docs/quickstart.md) · [Try It Now Template (`git-syspec-starter`)](https://github.com/andreac998/git-syspec-starter) · [Verified Examples Catalog](examples/README.md)
- **Architecture & Workflow:** [How It Works (`1:N` & Hashing)](docs/how-it-works.md) · [Greenfield & Brownfield Adoption Guide](docs/adoption-guide.md) · [Edge Cases Playbook](docs/edge-cases.md) · [Tool Comparisons](docs/comparisons.md)
- **AI Agents & MCP:** [Multi-Agent Presets Guide](docs/agents/README.md) · [Portable Agent Skill (`SKILL.md`)](skills/git-syspec/SKILL.md) · [Native MCP Server (`docs/mcp.md`)](docs/mcp.md)
- **CI/CD, Editor & Tooling:** [GitHub Action (`git-syspec-action@v1`)](https://github.com/andreac998/git-syspec-action) · [VS Code & Open VSX Extension (`git-syspec-vscode`)](https://github.com/andreac998/git-syspec-vscode) · [CI/CD & Local Hooks (`docs/ci-cd.md`)](docs/ci-cd.md) · [`.syspec.json` JSON Schema](schemas/syspec.v1.schema.json) · [Packaging & Registries](packaging/README.md)

## Contributing, Security & License

- See [CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), [SECURITY.md](SECURITY.md), and [CHANGELOG.md](CHANGELOG.md).
- MIT License — `Copyright (c) 2026 Andrea Cozzolino`. See [LICENSE](LICENSE) for full text.
