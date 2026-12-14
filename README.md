# `git-syspec` — Sync Your Spec Git

> Git-native, language-agnostic CLI extension for keeping canonical specifications synchronized with one or more code repositories (`1:N` topology) in agentic development workflows.

**License:** MIT License (`Copyright (c) 2026 Andrea Cozzolino`)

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
- **Agent Continuity (`AGENT.md` + `openProposals`):** idempotent injection of `<!-- syspec:start -->` / `<!-- syspec:end -->` directives and cross-session anti-loop proposal tracking.

## Build from Source

```bash
go build -o git-syspec ./cmd/git-syspec
```

Cross-compilation examples:

```bash
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o dist/git-syspec-linux-amd64 ./cmd/git-syspec
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -o dist/git-syspec-darwin-arm64 ./cmd/git-syspec
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o dist/git-syspec-windows-amd64.exe ./cmd/git-syspec
```
