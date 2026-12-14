#!/usr/bin/env bash
set -euo pipefail

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/app"
mkdir -p "$REPO"
git -C "$REPO" init -q
git -C "$REPO" symbolic-ref HEAD refs/heads/main
git -C "$REPO" config user.name "Demo Dev"
git -C "$REPO" config user.email "demo@example.com"

printf 'package main\nfunc main(){}\n' > "$REPO/main.go"
git -C "$REPO" add main.go
git -C "$REPO" commit -qm "chore: initial commit"

(cd "$REPO" && git syspec init --mode embedded --embedded-dir .specs --specs "specs/**/*.md" --json >/dev/null)

mkdir -p "$REPO/.specs/specs"
printf '# Greeting v1\nPrint hello.\n' > "$REPO/.specs/specs/greeting.md"
git -C "$REPO/.specs" config user.name "Demo Dev"
git -C "$REPO/.specs" config user.email "demo@example.com"
git -C "$REPO/.specs" add specs/greeting.md
git -C "$REPO/.specs" commit -qm "docs: add greeting spec"

# Expect exit 2 for UNKNOWN under --fail-on-unknown
set +e
(cd "$REPO" && git syspec drift --fail-on-drift --fail-on-unknown --json >/dev/null)
CODE=$?
set -e
test "$CODE" -eq 2

(cd "$REPO" && git syspec start --spec specs/greeting.md --note "WIP greeting" --stage --json >/dev/null)

printf 'package main\nimport "fmt"\nfunc main(){ fmt.Println("hello") }\n' > "$REPO/main.go"
git -C "$REPO" add main.go
git -C "$REPO" commit -qm "feat: implement greeting"
(cd "$REPO" && git syspec mark --spec specs/greeting.md --commit HEAD --files-mode merge --stage --json >/dev/null)
git -C "$REPO" commit -qm "chore(syspec): mark greeting aligned"
(cd "$REPO" && git syspec drift --fail-on-drift --json >/dev/null)

# Update spec -> SPEC_DRIFT (exit 2) -> realign
printf '# Greeting v2\nPrint hello git-syspec.\n' > "$REPO/.specs/specs/greeting.md"
git -C "$REPO/.specs" add specs/greeting.md
git -C "$REPO/.specs" commit -qm "docs: update greeting"
set +e
(cd "$REPO" && git syspec drift --fail-on-drift --json >/dev/null)
CODE=$?
set -e
test "$CODE" -eq 2

printf 'package main\nimport "fmt"\nfunc main(){ fmt.Println("hello git-syspec") }\n' > "$REPO/main.go"
git -C "$REPO" add main.go
git -C "$REPO" commit -qm "feat: update greeting"
(cd "$REPO" && git syspec mark --spec specs/greeting.md --commit HEAD --files-mode merge --stage --json >/dev/null)
git -C "$REPO" commit -qm "chore(syspec): realign greeting"

# Graduate to remote mode preserving mappings and history
git clone --bare -q "$REPO/.specs" "$TMP/specs-remote.git"
(cd "$REPO" && git syspec init --mode remote --remote "$TMP/specs-remote.git" --ref main --json >/dev/null)
(cd "$REPO" && git syspec drift --fail-on-drift --json >/dev/null)

echo "OK: 01-embedded-quickstart passed."
