#!/usr/bin/env bash
set -euo pipefail

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/monorepo"
mkdir -p "$REPO/services/billing" "$REPO/services/auth"
git -C "$REPO" init -q
git -C "$REPO" symbolic-ref HEAD refs/heads/main
git -C "$REPO" config user.name "Monorepo Dev"
git -C "$REPO" config user.email "dev@example.com"

printf 'module example.com/mono\n' > "$REPO/go.mod"
printf 'package billing\nvar V = 1\n' > "$REPO/services/billing/invoice.go"
printf 'package auth\nvar V = 1\n' > "$REPO/services/auth/token.go"
git -C "$REPO" add .
git -C "$REPO" commit -qm "chore: scaffold monorepo"

(cd "$REPO" && git syspec init --mode embedded --embedded-dir .specs --specs "specs/**/*.md" --shared-files "go.mod,README.md" --json >/dev/null)
mkdir -p "$REPO/.specs/specs"
printf '# Billing\n' > "$REPO/.specs/specs/billing.md"
printf '# Auth\n' > "$REPO/.specs/specs/auth.md"
git -C "$REPO/.specs" config user.name "Monorepo Dev"
git -C "$REPO/.specs" config user.email "dev@example.com"
git -C "$REPO/.specs" add .
git -C "$REPO/.specs" commit -qm "docs: add billing and auth specs"

(cd "$REPO" && git syspec mark --spec specs/billing.md --commit HEAD --files "services/billing/**" --watch "services/billing/**" --stage --json >/dev/null)
(cd "$REPO" && git syspec mark --spec specs/auth.md --commit HEAD --files "services/auth/**" --watch "services/auth/**" --stage --json >/dev/null)
git -C "$REPO" commit -qm "chore(syspec): mark billing and auth specs"

# Touch shared file go.mod -> zero CODE_SHIFTED noise
printf 'module example.com/mono\n// updated\n' > "$REPO/go.mod"
git -C "$REPO" add go.mod
git -C "$REPO" commit -qm "chore: update go.mod"
(cd "$REPO" && git syspec drift --fail-on-drift --strict-heuristics --json >/dev/null)

# Touch services/billing/invoice.go -> only billing reports CODE_SHIFTED
printf 'package billing\nvar V = 2\n' > "$REPO/services/billing/invoice.go"
git -C "$REPO" add services/billing/invoice.go
git -C "$REPO" commit -qm "refactor(billing): update invoice"
set +e
(cd "$REPO" && git syspec drift --fail-on-drift --strict-heuristics --json >/dev/null)
CODE=$?
set -e
test "$CODE" -eq 2

echo "OK: 03-monorepo-scoped passed."
