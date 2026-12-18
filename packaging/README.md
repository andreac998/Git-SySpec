# Maintainer Guide — Automated Registry Publishing

Every Git tag `v*.*.*` automatically builds and publishes all 6 static binaries (`linux`/`darwin`/`windows` × `amd64`/`arm64`) + `SHA256SUMS` to [GitHub Releases](https://github.com/andreac998/Git-SySpec/releases).

The downstream package manager publish jobs in `.github/workflows/release.yml` are **opt-in and fail-safe**: if a registry secret is not configured in the repository settings, that job skips cleanly without failing the release.

## Enabling Optional Channels

Configure any of the following repository secrets under **Settings → Secrets and variables → Actions**:

| Channel | Required Repository Secret | Additional Prerequisite |
| :--- | :--- | :--- |
| **npm** (`git-syspec` + `@git-syspec/*`) | `NPM_TOKEN` (automation token with publish access to `git-syspec` and `@git-syspec` scope) | Create the `@git-syspec` org/scope on npmjs.com |
| **PyPI** (`git-syspec` platform wheels) | `PYPI_API_TOKEN` (PyPI project or account API token) | None (first release creates the project on PyPI) |
| **Homebrew Tap** (`andreac998/tap/git-syspec`) | `HOMEBREW_TAP_GITHUB_TOKEN` (PAT with `contents: write` on `andreac998/homebrew-tap`) | Create the public repo `andreac998/homebrew-tap` |

## Local Dry-Run Verification

All packaging scripts are verified automatically in CI (`packaging-dry-run`), and can also be tested locally:

```powershell
$VER = "1.0.1" # set to the target SemVer release (without leading "v")

# 1. Cross-compile all 6 binaries + archives + SHA256SUMS
powershell -ExecutionPolicy Bypass -File .\packaging\scripts\verify-release.ps1 -Version $VER -OutDir dist

# 2. Generate npm platform packages + root wrapper
node .\packaging\npm\scripts\generate-platform-packages.js --version $VER --dist dist --out dist\npm --out-root dist\npm\git-syspec

# 3. Generate Homebrew formula from SHA256SUMS
node .\packaging\homebrew\scripts\generate-formula.js --version $VER --sums dist\SHA256SUMS --out dist\Formula\git-syspec.rb

# 4. Build PEP-427 platform wheels (requires Python 3.8+)
python3 .\packaging\pypi\scripts\build_wheels.py --version $VER --dist dist --out dist\wheels
```
