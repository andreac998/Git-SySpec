#!/usr/bin/env bash
set -euo pipefail

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

SPECS_WORK="$TMP/specs-work"
SPECS_BARE="$TMP/specs-remote.git"
mkdir -p "$SPECS_WORK/specs"
git -C "$SPECS_WORK" init -q
git -C "$SPECS_WORK" symbolic-ref HEAD refs/heads/main
git -C "$SPECS_WORK" config user.name "Author"
git -C "$SPECS_WORK" config user.email "author@example.com"
printf '# Search API\nReturns up to 20 results.\n' > "$SPECS_WORK/specs/search.md"
git -C "$SPECS_WORK" add .
git -C "$SPECS_WORK" commit -qm "docs: initial search spec"
git clone --bare -q "$SPECS_WORK" "$SPECS_BARE"
git -C "$SPECS_WORK" remote add origin "$SPECS_BARE"

REPO="$TMP/code"
mkdir -p "$REPO"
git -C "$REPO" init -q
git -C "$REPO" symbolic-ref HEAD refs/heads/main
git -C "$REPO" config user.name "Dev"
git -C "$REPO" config user.email "dev@example.com"
printf 'package search\nconst MaxLimit = 20\n' > "$REPO/search.go"
git -C "$REPO" add search.go
git -C "$REPO" commit -qm "feat: search v1"

(cd "$REPO" && git syspec init --mode remote --remote "$SPECS_BARE" --ref main --specs "specs/**/*.md" --json >/dev/null)
(cd "$REPO" && git syspec mark --spec specs/search.md --commit HEAD --stage --json >/dev/null)
git -C "$REPO" commit -qm "chore(syspec): mark search v1"

# Propose spec clarification and push branch to remote bare repo
printf '# Search API\nReturns up to 100 results with deterministic sort.\n' > "$TMP/search-v2.md"
PROP_OUT="$(cd "$REPO" && git syspec propose --spec specs/search.md --content-file "$TMP/search-v2.md" --message "docs: clarify limit 100" --push --json)"
echo "$PROP_OUT" | grep -q '"pushed": true'

# Verify openProposals lists the pending proposal
DRIFT_OUT="$(cd "$REPO" && git syspec drift --json)"
echo "$DRIFT_OUT" | grep -q '"specPath": "specs/search.md"'

# Simulate merging the proposal branch upstream in specs-repo
git -C "$SPECS_WORK" fetch -q origin
PROP_BRANCH="$(git -C "$SPECS_WORK" branch -r | grep 'origin/syspec/' | head -n 1 | tr -d ' ')"
git -C "$SPECS_WORK" merge -q --no-edit "$PROP_BRANCH"
git -C "$SPECS_WORK" push -q origin main

# Sync + prune cleans merged proposal artifacts and exposes SPEC_DRIFT
(cd "$REPO" && git syspec sync --prune --json >/dev/null)

# Refactor code and re-mark
printf 'package search\nconst MaxLimit = 100\n' > "$REPO/search.go"
git -C "$REPO" add search.go
git -C "$REPO" commit -qm "refactor(search): raise limit to 100"
(cd "$REPO" && git syspec mark --spec specs/search.md --commit HEAD --files-mode merge --stage --json >/dev/null)
git -C "$REPO" commit -qm "chore(syspec): align search v2"
(cd "$REPO" && git syspec drift --fail-on-drift --json >/dev/null)

echo "OK: 04-api-refactoring-propose passed."
