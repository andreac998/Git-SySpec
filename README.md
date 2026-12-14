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

> Git-native, language-agnostic CLI extension for keeping canonical specifications synchronized with one or more code repositories (`1:N` topology) in agentic development workflows.

<p align="center">
  <img src="assets/demo.svg" alt="git-syspec workflow demo: detect SPEC_DRIFT, commit implementation, mark spec aligned, and verify zero drift" width="860" />
</p>

## Overview

`git-syspec` binds every specification (identified by canonical `specPath` + streaming `specSha256`) to a specific `commitSha` inside each code repository's `.syspec.json` without requiring any cloud service or language runtime.

Installing `git-syspec` in your `PATH` automatically exposes it as a native Git subcommand:

```bash
git syspec init --mode remote --remote <specs-repo-url> --ref v1.0.0 --json
git syspec drift --fetch --fail-on-drift --json
git syspec mark --spec specs/auth.md --commit <commit-sha> --stage --json
git syspec propose --spec specs/auth.md --content-file updated.md --message "Clarify auth flow" --json
```

## Core Guarantees

- **Strict CLI Contract:** with `--json`, `stdout` emits exclusively valid JSON; diagnostics go to `stderr`. Deterministic exit codes: `0` (success), `1` (error), `2` (blocking drift under `--fail-on-drift`).
- **CLI Security & Non-Interactivity:** forces `GIT_TERMINAL_PROMPT=0`, separates pathspecs with `--`, validates arguments (`INVALID_ARGUMENT`), confines paths (`PATH_OUT_OF_BOUNDS`), and rejects plaintext credentials in URLs (`CREDENTIALS_IN_URL_FORBIDDEN`).
- **Dual `specs-repo` Modes:**
  - `remote` (recommended): shared bare cache in `git rev-parse --git-common-dir`, zero-checkout streaming reads via `git ls-tree` + `git cat-file --batch`, tag dereferencing (`^{commit}`), and `REF_DIVERGED` detection.
  - `embedded`: isolated local Git repo (`git -C <specsDir>`) automatically ignored in parent `.gitignore` with separate `codeRepoDirty` and `specsDirty` states.
  - Seamless migration `embedded` ↔ `remote` preserving mappings and history.
- **Canonical Streaming SHA-256:** O(1) memory single-pass hashing with Unicode NFC POSIX paths, 8 KB NUL + UTF-8 text/binary detection, UTF-8 BOM stripping, `CRLF` → `LF` normalization, Git LFS pointer detection, symlink policy, multi-file canonical framing (`<relPath_NFC_POSIX>\0<fileSha256>\n`), and `FILTER_CHANGED` fingerprinting.
- **Resilient Local State:** `.syspec.json` with `schemaVersion`, deterministic key/list ordering, atomic temp+fsync+rename writes, and PID+UTC lock files with automatic stale recovery (`STALE_LOCK_RECOVERED`).
- **Agent Continuity (`AGENTS.md` + `openProposals`):** idempotent injection of `<!-- syspec:start -->` / `<!-- syspec:end -->` directives and cross-session anti-loop proposal tracking.

## Installation & PATH Setup

### Prebuilt Release Binaries (Recommended)

Download the archive for your OS/architecture (`linux`/`darwin`/`windows` × `amd64`/`arm64`) from [GitHub Releases](https://github.com/andreac998/Git-SySpec/releases), verify against `SHA256SUMS`, and place `git-syspec` (`git-syspec.exe` on Windows) in a directory on your `PATH`.

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

### Install with Go

```bash
go install github.com/andreac998/Git-SySpec/cmd/git-syspec@latest
```

Or build and install from a local clone:

```bash
go install ./cmd/git-syspec
```

### Build from Source

```bash
go build -o git-syspec ./cmd/git-syspec
```

Place the compiled `git-syspec` (`git-syspec.exe` on Windows) binary in any directory listed in your `PATH` (for example `$HOME/go/bin`, `/usr/local/bin`, or `%USERPROFILE%\go\bin`). Git automatically discovers any executable named `git-syspec` in `PATH` and exposes it as `git syspec`.

Verify installation:

```bash
git syspec version --json
```

### Package Managers (Coming Soon)

Automated packaging pipelines for **Homebrew** (`andreac998/tap/git-syspec`), **npm** (`git-syspec`), and **PyPI** (`git-syspec`) are built and verified in CI, and will be enabled on public registries soon. In the meantime, use **Prebuilt Release Binaries** or **`go install`** above.

For maintainers: see [packaging/README.md](packaging/README.md) to enable opt-in automated publishing (`HOMEBREW_TAP_GITHUB_TOKEN`, `NPM_TOKEN`, `PYPI_API_TOKEN`).

### Troubleshooting: `git: 'syspec' is not a git command`

If Git reports `git: 'syspec' is not a git command` right after installing Go or `git-syspec`, your current terminal (or IDE integrated terminal) is still holding an older `PATH` snapshot:

1. **Recommended (permanent):** close and reopen your terminal — and **restart your IDE** if you are using an integrated terminal — so the updated `PATH` (including `$GOPATH/bin` / `%USERPROFILE%\go\bin`) is inherited.
2. **Immediate refresh in the current session:**
   - **Windows PowerShell:**
     ```powershell
     $env:Path = [System.Environment]::GetEnvironmentVariable("Path","Machine") + ";" + [System.Environment]::GetEnvironmentVariable("Path","User")
     git syspec version --json
     ```
   - **Windows Git Bash:**
     ```bash
     export PATH="$PATH:$HOME/go/bin"
     git syspec version --json
     ```
   - **Linux / macOS (`bash` / `zsh`):**
     ```bash
     export PATH="$PATH:$(go env GOPATH)/bin"
     git syspec version --json
     ```

### Cross-Compilation

```bash
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o dist/git-syspec-linux-amd64 ./cmd/git-syspec
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -o dist/git-syspec-darwin-arm64 ./cmd/git-syspec
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o dist/git-syspec-windows-amd64.exe ./cmd/git-syspec
```

## License

MIT License — `Copyright (c) 2026 Andrea Cozzolino`. See [LICENSE](LICENSE) for full text.
