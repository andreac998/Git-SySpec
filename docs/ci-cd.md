# CI/CD Integration & Local Git Hooks

Enforce specification alignment automatically on Pull Requests and local pushes using exit code `2` (`--fail-on-drift`), Markdown PR summaries (`--format markdown`), and GitHub workflow annotations (`--format github`).

---

## 1. GitHub Actions (`andreac998/git-syspec-action@v1`)

> **Important:** Always set `fetch-depth: 0` on `actions/checkout@v4` so `git-syspec` can verify commit reachability (`COMMIT_ORPHANED`) and heuristics (`CODE_SHIFTED`, `REVERTED_COMMIT`) instead of reporting `SHALLOW_HISTORY`.

### Standard PR Gate

```yaml
name: Spec Drift Gate

on:
  pull_request:
    branches: [main]

permissions:
  contents: read
  pull-requests: write

jobs:
  syspec-drift:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - uses: andreac998/git-syspec-action@v1
        with:
          fetch: true
          fail-on-drift: true
          comment-pr: auto
          job-summary: true
          annotations: true
```

### Private Remote `specs-repo` Authentication

Never embed credentials in `.syspec.json` (`CREDENTIALS_IN_URL_FORBIDDEN`). Pass a GitHub secret via `specs-token` (or `specs-ssh-key`):

```yaml
      - uses: andreac998/git-syspec-action@v1
        with:
          fetch: true
          fail-on-drift: true
          specs-token: ${{ secrets.SPECS_REPO_TOKEN }}
```

### Direct CLI Alternative (Zero Third-Party Action)

```yaml
      - name: Check specification drift
        shell: bash
        run: |
          VER="0.8.0"
          curl -fsSL "https://github.com/andreac998/Git-SySpec/releases/download/v${VER}/git-syspec_${VER}_linux_amd64.tar.gz" -o git-syspec.tar.gz
          curl -fsSL "https://github.com/andreac998/Git-SySpec/releases/download/v${VER}/SHA256SUMS" -o SHA256SUMS
          grep "git-syspec_${VER}_linux_amd64.tar.gz" SHA256SUMS | sed "s/git-syspec_${VER}_linux_amd64.tar.gz/git-syspec.tar.gz/" | sha256sum -c -
          tar -xzf git-syspec.tar.gz
          sudo mv git-syspec /usr/local/bin/git-syspec

          git syspec drift --fetch --this-repo --format markdown >> "$GITHUB_STEP_SUMMARY"
          git syspec drift --fetch --this-repo --fail-on-drift --format github
```

---

## 2. GitLab CI (`.gitlab-ci.yml`)

```yaml
syspec-drift:
  stage: test
  image: alpine:3.20
  variables:
    GIT_DEPTH: "0"
    SYSPEC_VERSION: "0.8.0"
  before_script:
    - apk add --no-cache git curl tar coreutils
    - curl -fsSL "https://github.com/andreac998/Git-SySpec/releases/download/v${SYSPEC_VERSION}/git-syspec_${SYSPEC_VERSION}_linux_amd64.tar.gz" -o archive.tar.gz
    - curl -fsSL "https://github.com/andreac998/Git-SySpec/releases/download/v${SYSPEC_VERSION}/SHA256SUMS" -o SHA256SUMS
    - grep "git-syspec_${SYSPEC_VERSION}_linux_amd64.tar.gz" SHA256SUMS | awk '{print $1 "  archive.tar.gz"}' | sha256sum -c -
    - tar -xzf archive.tar.gz -C /usr/local/bin git-syspec
  script:
    - git syspec drift --fetch --this-repo --fail-on-drift --json > syspec-drift-report.json
  artifacts:
    when: always
    paths:
      - syspec-drift-report.json
    expire_in: 14 days
```

---

## 3. Generic CI Recipe (CircleCI, Buildkite, Jenkins, Azure Pipelines)

1. Perform a full Git clone (`git fetch --unshallow` if your CI defaults to shallow clones).
2. Download the OS/arch binary archive from [GitHub Releases](https://github.com/andreac998/Git-SySpec/releases) and verify against `SHA256SUMS`.
3. Run:
   ```bash
   git syspec drift --fetch --fail-on-drift --timeout 60 --json
   ```
4. Handle deterministic exit codes:
   - `0` — All tracked specifications are aligned (and no blocking drift).
   - `1` — Configuration, network, auth, or Git error.
   - `2` — Blocking specification drift (`SPEC_DRIFT`, `SPEC_REMOVED`, `SPEC_MOVED`, `COMMIT_ORPHANED`, `FILTER_CHANGED`, `CASE_MISMATCH`, or `UNKNOWN` if `--fail-on-unknown` is enabled).

---

## 4. Local Git Hooks

### `pre-commit`

Add to `.pre-commit-config.yaml`:

```yaml
repos:
  - repo: https://github.com/andreac998/Git-SySpec
    rev: v0.8.0
    hooks:
      - id: git-syspec-drift
      # Or use `git-syspec-drift-strict` to also block on CODE_SHIFTED / REVERTED_COMMIT
```

Install the hook:
```bash
pre-commit install --hook-type pre-push
```

### `lefthook`

Add to `lefthook.yml`:
```yaml
pre-push:
  commands:
    syspec-drift:
      run: git syspec drift --fail-on-drift
```

### `husky`

Add to `.husky/pre-push`:
```bash
#!/usr/bin/env sh
git syspec drift --fail-on-drift
```
