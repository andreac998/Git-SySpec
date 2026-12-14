#!/usr/bin/env bash
set -euo pipefail

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

SPECS_WORK="$TMP/specs-work"
SPECS_BARE="$TMP/specs-remote.git"
mkdir -p "$SPECS_WORK/specs"
git -C "$SPECS_WORK" init -q
git -C "$SPECS_WORK" symbolic-ref HEAD refs/heads/main
git -C "$SPECS_WORK" config user.name "Spec Author"
git -C "$SPECS_WORK" config user.email "specs@example.com"
printf '# Orders API v1\nGET /orders returns JSON list.\n' > "$SPECS_WORK/specs/orders-api.md"
git -C "$SPECS_WORK" add .
git -C "$SPECS_WORK" commit -qm "docs: orders API v1"
git clone --bare -q "$SPECS_WORK" "$SPECS_BARE"
git -C "$SPECS_WORK" remote add origin "$SPECS_BARE"

setup_code_repo() {
  local dir="$1" file="$2"
  mkdir -p "$dir"
  git -C "$dir" init -q
  git -C "$dir" symbolic-ref HEAD refs/heads/main
  git -C "$dir" config user.name "Dev"
  git -C "$dir" config user.email "dev@example.com"
  printf '// v1\n' > "$dir/$file"
  git -C "$dir" add "$file"
  git -C "$dir" commit -qm "feat: orders v1"
  (cd "$dir" && git syspec init --mode remote --remote "$SPECS_BARE" --ref main --specs "specs/**/*.md" --json >/dev/null)
  (cd "$dir" && git syspec mark --spec specs/orders-api.md --commit HEAD --stage --json >/dev/null)
  git -C "$dir" commit -qm "chore(syspec): mark orders v1"
}

setup_code_repo "$TMP/service-api" "server.go"
setup_code_repo "$TMP/client-web" "client.ts"

# Push orders API v2 upstream
printf '# Orders API v2\nGET /orders supports ?cursor= pagination.\n' > "$SPECS_WORK/specs/orders-api.md"
git -C "$SPECS_WORK" add specs/orders-api.md
git -C "$SPECS_WORK" commit -qm "docs: add cursor pagination"
git -C "$SPECS_WORK" push -q origin main

# Both repos sync and independently detect SPEC_DRIFT (exit 2)
for repo in "$TMP/service-api" "$TMP/client-web"; do
  (cd "$repo" && git syspec sync --json >/dev/null)
  set +e
  (cd "$repo" && git syspec drift --fail-on-drift --json >/dev/null)
  CODE=$?
  set -e
  test "$CODE" -eq 2
done

# service-api aligns first while client-web remains drifted until ready
printf '// v2 cursor pagination\n' > "$TMP/service-api/server.go"
git -C "$TMP/service-api" add server.go
git -C "$TMP/service-api" commit -qm "feat: add cursor pagination"
(cd "$TMP/service-api" && git syspec mark --spec specs/orders-api.md --commit HEAD --files-mode merge --stage --json >/dev/null)
git -C "$TMP/service-api" commit -qm "chore(syspec): align orders v2"
(cd "$TMP/service-api" && git syspec drift --fail-on-drift --json >/dev/null)

echo "OK: 02-remote-1-to-n passed."
