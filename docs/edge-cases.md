# Edge Cases & Troubleshooting Playbook

Concrete guide to every anomaly and heuristic signal `git-syspec` can report, why it happens, and how to resolve it in one command.

---

### 1. A specification was renamed or moved (`SPEC_MOVED`)
- **What happens:** A spec file moved from `specs/auth.md` to `specs/security/auth.md` with identical content (`specSha256`).
- **What `git-syspec` reports:** `SPEC_MOVED` with `fromPath` and `toPath` (blocking under `--fail-on-drift`).
- **How to resolve:** Re-mark the new path against the existing implementation commit (or current `HEAD`):
  ```bash
  git syspec mark specs/security/auth.md --commit <commitSha>
  ```

### 2. A specification was deleted (`SPEC_REMOVED`)
- **What happens:** A mapped spec no longer exists in the pinned `specs-repo` revision.
- **What `git-syspec` reports:** `SPEC_REMOVED` (blocking).
- **How to resolve:** Confirm with the team whether the deletion was intentional. If intentional, clean up obsolete code and remove the obsolete mapping cleanly (auto-commits `.syspec.json`; pass `--no-commit` or `--stage` to opt out):
  ```bash
  git syspec mark --remove <specPath>
  # Or remove every SPEC_REMOVED mapping at once:
  git syspec mark --remove-missing
  ```

### 3. A marked commit was reverted (`REVERTED_COMMIT`)
- **What happens:** Someone ran `git revert <markedCommit>` after the spec was marked aligned.
- **What `git-syspec` reports:** Heuristic signal `REVERTED_COMMIT` (with `revertingCommit` and detection method `message` or `patch-id`). Informational by default; blocking under `--strict-heuristics`.
- **How to resolve:** Verify whether the specification is still satisfied. If not, re-implement or re-mark with the corrective commit.

### 4. Squash merge, rebase, or `git commit --amend` (`COMMIT_ORPHANED` / `UNMERGED_COMMIT`)
- **What happens:** Rewriting a commit that was already recorded in `.syspec.json` makes the recorded `commitSha` unreachable from `HEAD`.
- **What `git-syspec` reports:** `COMMIT_ORPHANED` (blocking) when unreachable from `HEAD`; `UNMERGED_COMMIT` (informational) when reachable from `HEAD` but not yet merged into `baseBranch`.
- **How to resolve:** Never `--amend` a marked commit. If history was intentionally squashed/rebased, re-mark against the new commit SHA:
  ```bash
  git syspec mark <specPath>
  ```

### 5. Upstream `specs-repo` history was force-pushed (`REF_DIVERGED`)
- **What happens:** The remote `pinnedRef` moved non-fast-forward relative to `resolvedCommit`.
- **What `git-syspec` reports:** `REF_DIVERGED` on `drift --fetch` and blocks `sync` by default so silent history rewrites never slip through.
- **How to resolve:** Inspect the upstream history first; if the rewrite is expected, explicitly accept it:
  ```bash
  git syspec sync --allow-diverged
  ```

### 6. Indexing filters changed (`FILTER_CHANGED`)
- **What happens:** `specs.filters` (`include`, `exclude`, or `symlinkPolicy`) changed locally, altering `filterFingerprint`.
- **What `git-syspec` reports:** `FILTER_CHANGED` (blocking), separating local filter edits from real spec content drift.
- **How to resolve:** Note that changing `specRoots` (including migrating to globs like `"specs/**/*.md"`) does **not** trigger `FILTER_CHANGED`. If you intentionally changed `specs.filters`, re-mark affected specs after confirming their content is still aligned.

### 7. New spec vs spec in progress (`UNKNOWN`, `BUILDING`, `SPEC_ALREADY_BUILDING`)
- **What happens:** A newly discovered spec has no mapping (`UNKNOWN`), or a teammate claimed it via `git syspec start` (`BUILDING`).
- **What `git-syspec` reports:** `UNKNOWN` and `BUILDING` are non-blocking by default. If a spec changes while `BUILDING`, `drift` adds the `SPEC_DRIFT` signal to alert the assignee. Attempting to `start` a spec already owned by someone else returns `SPEC_ALREADY_BUILDING`.
- **How to resolve:** Coordinate with the assignee, pass `--force` only to intentionally reassign, or release with `git syspec start <spec> --cancel`.

### 8. Monorepo false-positive `CODE_SHIFTED`
- **What happens:** Edits to shared manifests (`go.mod`, `package.json`, `README.md`) or unrelated services trigger `CODE_SHIFTED`.
- **How to resolve:** Scope each spec with `--files` and `--watch` on `mark`, and register global/per-spec `sharedFiles` (supporting `!negation` patterns for critical files inside shared directories).

### 9. Shallow clones, Git LFS, and Sparse-Checkout in CI
- **`SHALLOW_HISTORY`:** CI cloned with `fetch-depth: 1`. Fix by setting `fetch-depth: 0` (GitHub Actions) or `GIT_DEPTH: "0"` (GitLab CI).
- **`LFS_POINTER_DETECTED`:** Non-fatal warning confirming the LFS object was hashed deterministically on pointer metadata without fetching large binaries.
- **`SPARSE_CHECKOUT_ACTIVE`:** Non-fatal warning; specs hidden by sparse-checkout are not falsely reported as `SPEC_REMOVED`.
- **Quick check:** Run `git syspec doctor --network` to diagnose environment, locks, Git version, markers, and remote connectivity in one shot.
