# Security Policy

## Supported Versions

Security fixes are backported to the active `v0.x` minor release line:

| Version | Supported |
| :--- | :--- |
| Latest `v0.6.x` | Yes |
| Previous `v0.5.x` | Security fixes during transition |
| `< v0.5.0` | No (please upgrade) |

## Reporting a Vulnerability (Responsible Disclosure)

Please **do not** report security vulnerabilities through public GitHub issues or pull requests.

Instead, report vulnerabilities confidentially using **GitHub Private Vulnerability Reporting**:

- Open a private advisory at https://github.com/andreac998/Git-SySpec/security/advisories/new

Include:
1. Affected `git-syspec` version (`git syspec version --json`), OS, and Git version.
2. Clear reproduction steps or a minimal proof of concept.
3. Potential security impact (e.g., command/option injection, path traversal, credential leak).

We aim to acknowledge reports within **72 hours** and coordinate a patched release before public disclosure.

## Security Model & CLI Guarantees

`git-syspec` enforces defense-in-depth across every Git subprocess and file operation:

- **Non-interactive execution:** Forces `GIT_TERMINAL_PROMPT=0` and `GCM_INTERACTIVE=never` with configurable network timeouts so CI and agents never hang waiting for credentials.
- **No plaintext credentials in URLs or logs:** `security.ValidateRemoteURL` rejects URLs containing embedded usernames/passwords/tokens (`CREDENTIALS_IN_URL_FORBIDDEN`), and URL masking sanitizes diagnostics.
- **Path perimeter confinement:** `security.NormalizeSpecPath` and `JoinWithinRoot` enforce Unicode NFC POSIX paths and block directory traversal, absolute paths, and symlink escapes (`PATH_OUT_OF_BOUNDS`).
- **Option-injection hardening:** All Git pathspecs are separated with `--`, and refs/commits/specs reject leading `-` and control characters (`INVALID_ARGUMENT`).
- **Release verification:** Every GitHub Release publishes `SHA256SUMS` covering all 6 static cross-compiled archives (`linux`/`darwin`/`windows` × `amd64`/`arm64`). Always verify checksums before installing prebuilt binaries.
