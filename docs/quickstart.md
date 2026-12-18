# 5-Minute Quickstart

Go from an empty Git repository to detecting your first `SPEC_DRIFT`, claiming work with `start`, marking a commit aligned, and verifying zero drift — completely offline using `embedded` mode.

## Step 0 — Verify Prerequisites

Requires **Git >= 2.20** and `git-syspec` on your `PATH`:

```bash
git --version
git syspec version --json
```

Expected JSON output:
```json
{
  "schemaVersion": 1,
  "version": "0.10.0",
  "command": "version",
  "ok": true,
  "exitCode": 0,
  "data": {
    "license": "MIT",
    "name": "git-syspec",
    "version": "0.10.0"
  }
}
```

## Step 1 — Create a Fresh Code Repository

**Linux / macOS / Git Bash:**
```bash
mkdir syspec-demo && cd syspec-demo
git init
git symbolic-ref HEAD refs/heads/main
printf 'package main\n\nfunc main() {}\n' > main.go
git add main.go
git commit -m "chore: initial commit"
```

**Windows PowerShell:**
```powershell
mkdir syspec-demo; Set-Location syspec-demo
git init
git symbolic-ref HEAD refs/heads/main
Set-Content -Path main.go -Value "package main`n`nfunc main() {}"
git add main.go
git commit -m "chore: initial commit"
```

## Step 2 — Initialize `git-syspec` (Zero Flags)

```bash
git syspec init
```

This creates `.syspec.json`, initializes an isolated embedded Git repository in `.specs/`, adds `.specs/` to `.gitignore`, and injects the managed `git-syspec` block into `AGENTS.md`. *(Pass `--dir specs` if you only want to track files under `.specs/specs/`.)*

## Step 3 — Add Your First Specification

**Linux / macOS / Git Bash:**
```bash
mkdir -p .specs/specs
printf '# Greeting Specification\n\nGreet the caller with "Hello, World!".\n' > .specs/specs/greeting.md
git -C .specs add specs/greeting.md
git -C .specs commit -m "docs: add greeting spec"
```

**Windows PowerShell:**
```powershell
New-Item -ItemType Directory -Force .specs\specs | Out-Null
Set-Content -Path .specs\specs\greeting.md -Value "# Greeting Specification`n`nGreet the caller with `"Hello, World!`"."
git -C .specs add specs/greeting.md
git -C .specs commit -m "docs: add greeting spec"
```

## Step 4 — Detect the New Specification (`UNKNOWN`)

Run `drift` (adding `--fail-on-unknown` when you want unmapped specs to exit `2`):

```bash
git syspec drift --fail-on-drift --fail-on-unknown
```

Expected human output (exit code `2`):
```text
git-syspec drift  mode=embedded  ref=(local)  commit=<short-sha>
  working trees: code=dirty(untracked)  specs=clean

SPEC PATH          STATUS     COMMIT  SIGNALS / DETAILS
specs/greeting.md  ? UNKNOWN  -       -
```

Or machine-readable JSON:
```bash
git syspec drift --json
```

Optional: browse specs in the built-in local viewer or claim the specification while working in a team so others see `BUILDING` (auto-commits `.syspec.json` cleanly):
```bash
git syspec view
git syspec start greeting --note "Implementing greeting"
```

## Step 5 — Implement Code, Commit Code First, Then `mark`

**Linux / macOS / Git Bash:**
```bash
printf 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("Hello, World!") }\n' > main.go
git add main.go
git commit -m "feat: implement greeting spec"
```

**Windows PowerShell:**
```powershell
Set-Content -Path main.go -Value 'package main' + "`n`nimport `"fmt`"`n`nfunc main() { fmt.Println(`"Hello, World!`") }"
git add main.go
git commit -m "feat: implement greeting spec"
```

Now bind your active `BUILDING` specification to that commit (zero arguments needed after `start`, or pass `git syspec mark greeting`; defaults to latest code commit, `--files-mode merge`, auto-records the current branch, and commits `.syspec.json` in an isolated commit):

```bash
git syspec mark
```

*(Pass `--stage` or `--no-commit` if you prefer to commit `.syspec.json` manually. Never combine code changes and `.syspec.json` into the same commit, and never `git commit --amend` a commit already marked in `.syspec.json`.)*

## Step 6 — Verify Zero Drift (`ALIGNED`)

```bash
git syspec drift --fail-on-drift
```

Expected output (exit code `0`):
```text
SPEC PATH          STATUS     COMMIT      SIGNALS / DETAILS
specs/greeting.md  ✓ ALIGNED  <short-sha> branch main
```

## Step 7 — Modify the Spec, Inspect `SPEC_DRIFT`, and Realign

Update the specification in `.specs/specs/greeting.md`:

```bash
printf '# Greeting Specification\n\nGreet the caller with "Hello, git-syspec!".\n' > .specs/specs/greeting.md
git -C .specs add specs/greeting.md
git -C .specs commit -m "docs: update greeting message"
```

Check drift and inspect the exact unified diff (bare `git syspec diff` automatically diffs all drifted specs):
```bash
git syspec drift --fail-on-drift        # exits 2 (SPEC_DRIFT)
git syspec diff
```

Update `main.go`, commit the code change, and mark aligned again:
```bash
printf 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("Hello, git-syspec!") }\n' > main.go
git add main.go
git commit -m "feat: update greeting message"
git syspec mark greeting
git syspec drift --fail-on-drift        # exits 0 (ALIGNED)
```

## Step 8 — Graduate to `remote` Mode (`1:N` Topology)

When a second code repository needs to share the same canonical specifications, push `.specs/` to a dedicated Git remote and migrate without losing any mappings or history (remote mode auto-detects the default branch and defaults to `this-repo` scope so unmapped specs targeting other repositories are skipped cleanly):

```bash
git syspec init https://github.com/<org>/<specs-repo>.git --dir specs
```

All existing mappings, `history`, `watchedFiles`, and `sharedFiles` are preserved automatically.
