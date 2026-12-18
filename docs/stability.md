# `v1.x` Stability & Compatibility Promise

Starting with **`v1.0.0`**, `git-syspec` follows [Semantic Versioning 2.0.0](https://semver.org/) and commits to strict backward compatibility across all `v1.x` minor and patch releases.

This document defines the exact surfaces covered by the `v1.x` stability guarantee.

---

## 1. `.syspec.json` Schema (`schemaVersion: 1`)

- **Schema:** Governed by [`schemas/syspec.v1.schema.json`](../schemas/syspec.v1.schema.json) and referenced via `"$schema"` on freshly initialized configs.
- **Backward compatibility:** Every `v1.x` binary will read and write existing `schemaVersion: 1` files without breaking fields, renaming keys, or requiring manual migrations.
- **Additive evolution only:** Future `v1.x` releases may add optional fields with safe defaults; existing fields keep their types, semantics, and deterministic NFC POSIX sorting.
- **Breaking schema changes** will only occur in a `v2.0.0` major release with an explicit `schemaVersion: 2` bump and automated migration path.

## 2. Canonical Hashing Invariants (`specSha256`)

The canonical streaming SHA-256 algorithm in `internal/canon` is **frozen for `v1.x`**:

- **Text normalization:** UTF-8 BOM (`\uFEFF`) stripped, `\r\n` normalized to `\n`, streamed in bounded chunks without full-file buffering.
- **Binary preservation:** Files containing NUL bytes (`0x00`) in the leading 8 KB or invalid UTF-8 sequences are hashed byte-for-byte with zero newline mutation.
- **Directory specifications:** Deterministic sorted NFC POSIX framing (`<relPath_NFC_POSIX>\0<fileSha256>\n`).
- **Git LFS pointers:** Valid Git LFS pointer files are hashed deterministically on pointer metadata without fetching large binary blobs.
- **Guarantee:** Upgrading across any `v1.x` release will **never** cause false `SPEC_DRIFT` on previously marked specifications.

## 3. CLI, `--json` Envelope & Exit Codes

- **Exit codes:**
  - `0` — Success (or zero blocking drift).
  - `1` — Operational, argument, Git, security, or configuration error.
  - `2` — Blocking specification drift detected under `git syspec drift --fail-on-drift` (or `--fail-on-unknown` / `--strict-heuristics` / `REF_DIVERGED`).
- **Strict `--json` stdout contract:** When `--json` (or `--format json`) is passed, `stdout` emits **exclusively** one valid JSON `Envelope` (`command`, `ok`, `exitCode`, `version`, `warnings`, `data`, `error`) — including on `INVALID_ARGUMENT` or fatal errors. All diagnostics go to `stderr`.
- **Command & flag stability:**
  - All primary subcommands (`init`, `drift`, `status`, `start`, `mark`, `propose`, `sync`, `prune`, `show`, `diff`, `view`, `doctor`, `completion`, `mcp`, `version`, `help`) and their documented flags remain supported across `v1.x`.
  - Legacy flags retained for compatibility (such as `--spec`, `--all-building`, `--commit-config`, `--prune`, `--content-file`) continue to work throughout `v1.x`.
- **Human TTY output** (`stdout` without `--json`) may receive visual polish and readability improvements in minor releases; scripts and CI pipelines should rely on `--json`, `--format markdown|github`, and exit codes.

## 4. Built-in MCP Server (`git syspec mcp`)

- Tool names (`syspec_drift`, `syspec_show`, `syspec_diff`, `syspec_doctor`, `syspec_start`, `syspec_mark`, `syspec_propose`, `syspec_sync`) and their documented required/optional JSON Schema parameters are stable across `v1.x`.
- New optional parameters or tools may be added in minor releases without breaking existing MCP clients.
- `--read-only` strictly disables all mutation tools (`READ_ONLY_MODE`).

## 5. Minimum Requirements & Deprecation Policy

- **Git:** `>= 2.20` across Linux, macOS, and Windows (`amd64` and `arm64`).
- **Zero-cloud guarantee:** `git-syspec` never calls external telemetry, SaaS APIs, or cloud endpoints; network access is strictly limited to user-configured Git remotes and optional `gh`/`glab` PR creation when explicitly requested.
- **Deprecation policy:** Any feature scheduled for removal in a future major version (`v2.0.0`) will be documented in `CHANGELOG.md` and emit non-breaking notice for at least one minor `v1.x` release before removal.
