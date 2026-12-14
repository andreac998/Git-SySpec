## Summary

<!-- Describe what this PR changes and why. -->

## Related Issue / Specification

- Spec(s): `specs/...`
- Issue(s): #

## Checklist

- [ ] `go test -race -count=1 ./...` passes locally (all tests isolated in `t.TempDir()`)
- [ ] Commit messages follow Conventional Commits (`<type>(<scope>): <imperative summary>`)
- [ ] Code changes and `.syspec.json` updates are in separate commits (never `--amend` a marked commit)
- [ ] `--json` strict contract preserved (exclusively valid JSON on `stdout`, diagnostics on `stderr`, no panics)
- [ ] No new external Go dependencies added to `go.mod` without prior approval
- [ ] Cross-OS safe (no hardcoded `.exe` or `\`; Git >= 2.20 compatible; Git subprocesses confined to `internal/gitx`)
- [ ] `README.md` / `docs/` / `assets/demo.svg` updated if human CLI output or positioning changed
