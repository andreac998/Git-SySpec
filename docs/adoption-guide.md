# Adoption Guide: Greenfield & Brownfield Teams

You do not need to rewrite your repository or document every legacy file to benefit from `git-syspec`. Follow the path that matches your project.

---

## Scenario A — New Project (Greenfield)

1. **Start fast in `embedded` mode** with the standard `AGENTS.md` template and glob auto-discovery:
   ```bash
   git syspec init --mode embedded --embedded-dir .specs --specs "specs/**/*.md" --template standard
   ```
2. **Write 2–3 high-leverage specifications first** (architecture boundaries, primary API contract, data model) inside `.specs/specs/` and commit them in `.specs`.
3. **Follow the lifecycle from day one:**
   - Check `git syspec drift` at task start.
   - Optionally claim active work with `git syspec start --spec specs/api.md --stage`.
   - Commit code first, then run `git syspec mark --spec specs/api.md --commit HEAD --files-mode merge --stage` and commit `.syspec.json` separately.
4. **Enable advisory CI early** (`fail-on-drift: false`), then flip to `fail-on-drift: true` once core specs stabilize.
5. **Graduate to `remote` mode** the moment a second repository (e.g., web frontend or mobile client) needs the same specifications:
   ```bash
   git syspec init --mode remote --remote https://github.com/<org>/<specs-repo>.git --ref main
   ```

---

## Scenario B — Existing Codebase (Brownfield, Zero Big-Bang)

Adopt `git-syspec` incrementally without halting ongoing feature work:

### Phase 1 (Week 1) — Scope to 1–2 High-Churn Modules
- Track only the most critical or frequently drifting specs using `--specs` (e.g., `--specs "specs/payments.md,specs/auth.md"` or `--specs "specs/critical/*.md"`).
- Use `--watch` (e.g., `--watch "services/payments/**"`) to get targeted `CODE_SHIFTED` signals only for those modules.
- Run CI in advisory mode (`fail-on-drift: false`, `job-summary: true`) so developers see drift reports on PRs without blocking merges.

### Phase 2 (Weeks 2–3) — Expand & Silence Shared-File Noise
- Add newly written specs via glob auto-discovery (`--specs "specs/**/*.md"`). Unmapped future specs show as non-blocking `UNKNOWN`.
- Configure `sharedFiles` for manifests touched by everyone:
  ```bash
  git syspec init --shared-files "go.mod,go.sum,package.json,package-lock.json,README.md"
  ```
- Enable multi-agent presets (`--agent-preset copilot,claude,cursor`) and/or `git syspec mcp` so coding agents follow the exact same rules as humans.

### Phase 3 — Turn On Blocking PR Gates
- Switch CI to `fail-on-drift: true` (`exit code 2` on `SPEC_DRIFT`, `SPEC_REMOVED`, `SPEC_MOVED`, `COMMIT_ORPHANED`).
- Keep `UNKNOWN` non-blocking for upcoming roadmap specs, or add `--fail-on-unknown` on repositories that enforce 100% coverage.

---

## Team & AI Agent Collaboration Tips

- **Prevent duplicate work:** Have team members and agents claim specs with `git syspec start --spec <path> --stage` so `BUILDING` (with `assignee` and `branch`) is visible across the team.
- **Review spec changes like code:** Use `git syspec propose --push --create-pr` so specification edits go through Pull Request review on the `specs-repo`, then run `git syspec sync --prune` once merged.
- **Minimal merge conflicts on `.syspec.json`:** `git-syspec` sorts keys, paths, mappings, and history deterministically on every write, keeping parallel PR diffs small and easy to merge.
