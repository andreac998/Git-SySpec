package agentmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

const skillFrontmatter = `---
name: git-syspec
description: Synchronize code with canonical Git-tracked specifications (.syspec.json) using git-syspec drift, show, diff, start, mark, propose, and sync with cross-session anti-loop guards.
---`

// CanonicalSkillBlock returns the managed SKILL.md protocol wrapped in syspec markers.
func CanonicalSkillBlock() string {
	return StartMarker + `
# ` + "`git-syspec`" + ` Agent Skill

Use this skill whenever a repository contains a ` + "`.syspec.json`" + ` file or the user asks to check specification drift, implement a specification, claim work in progress, or propose a specification change.

## 1. Task Start (Mandatory Read-Only Inspection)

1. Run:
   ` + "```bash" + `
   git syspec drift --json
   ` + "```" + `
   *(Fresh remote hubs default to ` + "`\"repoScope\": \"this-repo\"`" + ` so unmapped specs targeting only other repositories are skipped automatically; pass ` + "`--all-repos`" + ` to inspect all repos, ` + "`--branch <name>`" + ` to filter by branch, or ` + "`git syspec drift <spec>`" + ` for a single spec.)*
   - Never silently mutate the pinned specification ref (` + "`pinnedRef`" + ` / ` + "`resolvedCommit`" + `) mid-task.
2. Interpret each entry in ` + "`data.specs`" + `:
   - **` + "`SPEC_DRIFT`" + `**: An already-implemented specification changed upstream. Inspect exact changes with ` + "`git syspec diff --json`" + ` (or ` + "`git syspec diff <spec> --json`" + `) and ` + "`git syspec show <spec> --json`" + `.
   - **` + "`UNKNOWN`" + `**: A discovered specification has no mapped implementation yet. Read it via ` + "`git syspec show <spec> --json`" + ` (or ` + "`git syspec show <dir>/<file> --json`" + ` for directory specs).
   - **` + "`BUILDING`" + `**: Another team member or agent is actively implementing the specification (see ` + "`building.assignee`" + `, ` + "`building.branch`" + `, ` + "`building.note`" + `). Do not duplicate their work; coordinate with the developer first.
   - **` + "`CODE_SHIFTED`, `REVERTED_COMMIT`, `UNMERGED_COMMIT`" + `**: Heuristic/informational signals — evaluate them carefully, do not treat them as automatic hard blockers.
3. Optional team coordination: when starting implementation of an ` + "`UNKNOWN`" + ` or ` + "`SPEC_DRIFT`" + ` specification in a shared repo, claim it with:
   ` + "```bash" + `
   git syspec start <specPath> --json
   ` + "```" + `
   *(Automatically records the current branch and commits ` + "`.syspec.json`" + ` in an isolated commit while respecting Git hooks; pass ` + "`--stage`" + ` or ` + "`--no-commit`" + ` to opt out.)*

## 2. Cross-Session Anti-Loop Guards

- **Check ` + "`openProposals`" + ` before proposing:** Always inspect ` + "`data.openProposals`" + ` from ` + "`git syspec drift --json`" + ` so you never create duplicate proposal branches or PRs across sessions.
- **Retry cap on test failures:** If tests or builds fail, inspect the error output, fix the root cause, and retry **at most 2 times**. If still failing, stop and ask the developer.
- **Never bypass Git hooks:** Never pass ` + "`--no-verify`" + `. If a hook blocks or modifies a commit (` + "`HOOK_INTERRUPTED`" + ` / ` + "`COMMIT_FAILED`" + `), diagnose and fix the underlying issue.

## 3. Human-in-the-Loop Confirmation Gates

Always stop and ask the developer for explicit confirmation before:
1. Acting on structural anomalies: ` + "`SPEC_REMOVED`" + ` (once confirmed intentional, remove obsolete mappings cleanly via ` + "`git syspec mark --remove <spec>`" + ` or ` + "`git syspec mark --remove-missing`" + ` rather than hand-editing ` + "`.syspec.json`" + `), ` + "`COMMIT_ORPHANED`" + `, ` + "`REF_DIVERGED`" + `, ` + "`FILTER_CHANGED`" + `, ` + "`CASE_MISMATCH`" + `.
2. Running ` + "`git syspec propose <spec> [file]`" + ` — especially with ` + "`--new`" + `, ` + "`--push`" + `, or ` + "`--create-pr`" + ` (` + "`--create-pr`" + ` automatically pushes the proposal branch). Piped stdin is detected automatically; on ` + "`--new`" + ` under ` + "`this-repo`" + ` scope, canonical ` + "`repo:`" + ` YAML frontmatter is injected automatically (pass ` + "`--all-repos`" + ` for shared specs or ` + "`--repo <url>`" + ` for explicit targets).
3. Running ` + "`git syspec sync --allow-diverged`" + ` or switching refs (` + "`git syspec sync <ref>`" + `).

After specification PRs are merged upstream, advance ` + "`resolvedCommit`" + `, prune merged local proposal artifacts, and commit ` + "`.syspec.json`" + ` in one step:
` + "```bash" + `
git syspec sync --json
` + "```" + `
*(Pass ` + "`--no-prune`" + ` or ` + "`--no-commit`" + ` to opt out of automatic pruning or committing.)*

## 4. Task Closure (Strict Commit Separation)

1. Run the project's test suite and verify all checks pass.
2. Commit **code changes first** (never mix ` + "`.syspec.json`" + ` into the code commit):
   ` + "```bash" + `
   git add <code-files>
   git commit -m "<type>(<scope>): <imperative summary>"
   ` + "```" + `
3. Bind the specification(s) to the new code commit and auto-commit ` + "`.syspec.json`" + ` in a dedicated commit (respecting Git hooks):
   ` + "```bash" + `
   git syspec mark <specPath> --json
   ` + "```" + `
   *(Or run bare ` + "`git syspec mark --json`" + ` to mark all active ` + "`BUILDING`" + ` specs on the current branch. Defaults to the latest code commit, ` + "`--files-mode merge`" + `, records ` + "`branch`" + ` and ` + "`history`" + `, and stores ` + "`specCommitSha`" + ` for O(1) future diffs. Pass ` + "`--no-commit`" + ` or ` + "`--stage`" + ` if committing ` + "`.syspec.json`" + ` manually.)*
4. If ` + "`data.configDirty`" + ` is ` + "`true`" + `, commit ` + "`.syspec.json`" + ` separately:
   ` + "```bash" + `
   git commit -m "chore(syspec): mark <specPath> aligned"
   ` + "```" + `
5. **Never run ` + "`git commit --amend`" + `** on a commit already marked in ` + "`.syspec.json`" + ` — rewriting its SHA causes ` + "`COMMIT_ORPHANED`" + `.
` + EndMarker
}

// CanonicalSkillMarkdown returns the complete canonical Agent Skill document matching
// skills/git-syspec/SKILL.md byte-for-byte (verified by unit test).
func CanonicalSkillMarkdown() string {
	return skillFrontmatter + "\n\n" + CanonicalSkillBlock() + "\n"
}

// InjectSkillFile creates or idempotently updates a SKILL.md file inside repoTopLevel
// while preserving any custom YAML frontmatter or user notes outside syspec markers.
func InjectSkillFile(repoTopLevel, relPath string) (InjectResult, error) {
	normRel, err := security.NormalizeSpecPath(repoTopLevel, relPath)
	if err != nil {
		return InjectResult{}, err
	}
	absPath, err := security.JoinWithinRoot(repoTopLevel, normRel)
	if err != nil {
		return InjectResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed creating parent directory for "+normRel, err)
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			content := CanonicalSkillMarkdown()
			if wErr := lock.WriteFileAtomic(absPath, []byte(content), 0644); wErr != nil {
				return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed writing "+normRel, wErr)
			}
			return InjectResult{Path: absPath, RelPath: normRel, Action: "created"}, nil
		}
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed reading "+normRel, err)
	}

	orig := string(raw)
	block := CanonicalSkillBlock()
	startIdx, endIdx, state := locateMarkers(orig)

	var updated string
	var action string
	switch state {
	case markersAmbiguous:
		return InjectResult{}, errs.New(errs.ErrAgentMarkersAmbiguous, normRel+" contains ambiguous, duplicated, unclosed, or out-of-order syspec:start/syspec:end markers; refusing to overwrite").
			WithDetails(map[string]any{"path": absPath, "agentFile": normRel})
	case markersNone:
		trimmed := strings.TrimRight(orig, "\r\n")
		if trimmed == "" {
			updated = CanonicalSkillMarkdown()
		} else {
			updated = trimmed + "\n\n" + block + "\n"
		}
		action = "appended"
	case markersValid:
		updated = orig[:startIdx] + block + orig[endIdx:]
		if updated == orig {
			return InjectResult{Path: absPath, RelPath: normRel, Action: "unchanged"}, nil
		}
		action = "updated"
	}

	if err := lock.WriteFileAtomic(absPath, []byte(updated), 0644); err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed updating "+normRel+" atomically", err)
	}
	return InjectResult{Path: absPath, RelPath: normRel, Action: action}, nil
}
