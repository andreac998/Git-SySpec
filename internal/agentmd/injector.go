package agentmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

const (
	PrimaryFileName  = "AGENTS.md"
	LegacyFileName   = "AGENT.md"
	FileName         = PrimaryFileName
	TemplateNone     = "none"
	TemplateStandard = "standard"
	StartMarker      = "<!-- syspec:start -->"
	EndMarker        = "<!-- syspec:end -->"
)

// InjectOptions configures target agent file resolution and initial template creation.
type InjectOptions struct {
	AgentFile string // Optional explicit relative path (e.g. "AGENTS.md" or "docs/AGENTS.md")
	Template  string // "none" (default) or "standard" (applied only when creating a new file)
}

// InjectResult summarizes how the agent instructions file was updated.
type InjectResult struct {
	Path    string `json:"path"`
	RelPath string `json:"relPath"`
	Action  string `json:"action"` // "created", "appended", "updated", "unchanged"
}

// ResolveFilePath determines the target agent instructions file deterministically:
//  1. Explicit configuredAgentFile (validated against PATH_OUT_OF_BOUNDS).
//  2. Existing AGENTS.md at repo root (AAIF standard).
//  3. Existing legacy AGENT.md at repo root (backward compatibility).
//  4. Default to AGENTS.md for fresh repositories.
func ResolveFilePath(repoTopLevel, configuredAgentFile string) (absPath, relPath string, err error) {
	if strings.TrimSpace(configuredAgentFile) != "" {
		normRel, nErr := security.NormalizeSpecPath(repoTopLevel, configuredAgentFile)
		if nErr != nil {
			return "", "", nErr
		}
		abs, jErr := security.JoinWithinRoot(repoTopLevel, normRel)
		if jErr != nil {
			return "", "", jErr
		}
		return abs, normRel, nil
	}

	primaryAbs := filepath.Join(repoTopLevel, PrimaryFileName)
	if _, statErr := os.Stat(primaryAbs); statErr == nil {
		return primaryAbs, PrimaryFileName, nil
	}

	legacyAbs := filepath.Join(repoTopLevel, LegacyFileName)
	if _, statErr := os.Stat(legacyAbs); statErr == nil {
		return legacyAbs, LegacyFileName, nil
	}

	return primaryAbs, PrimaryFileName, nil
}

// DefaultBlock returns the concise, signal-dense managed git-syspec protocol block (in English).
func DefaultBlock() string {
	return StartMarker + `
## git-syspec Operational Protocol

This repository uses ` + "`git-syspec`" + ` to keep code synchronized with canonical specifications (` + "`.syspec.json`" + `).

1. **Task Start:** Run ` + "`git syspec drift --json`" + ` before editing code (remote hubs default to ` + "`this-repo`" + ` scope; pass ` + "`--all-repos`" + ` to view other repos). Do not silently mutate the pinned specification ref mid-task.
2. **Lifecycle, Drift Handling & Cross-Session Anti-Loop:**
   - Inspect ` + "`SPEC_DRIFT`" + ` or ` + "`UNKNOWN`" + ` specs with ` + "`git syspec diff`" + ` / ` + "`git syspec show <spec>`" + ` before implementing. Respect ` + "`targetRepos`" + ` and specs already in ` + "`BUILDING`" + ` status owned by another team member (claim work with ` + "`git syspec start <spec>`" + `; it records ` + "`branch`" + ` and auto-commits ` + "`.syspec.json`" + `).
   - Treat ` + "`CODE_SHIFTED`" + `, ` + "`REVERTED_COMMIT`" + `, and ` + "`UNMERGED_COMMIT`" + ` as heuristic/informational signals to evaluate, not automatic blockers.
   - Inspect ` + "`openProposals`" + ` in ` + "`drift --json`" + ` before proposing changes so pending proposals are never duplicated across sessions.
   - Ask the developer for confirmation on structural anomalies (` + "`SPEC_REMOVED`" + `, ` + "`COMMIT_ORPHANED`" + `, ` + "`REF_DIVERGED`" + `, ` + "`FILTER_CHANGED`" + `; once a ` + "`SPEC_REMOVED`" + ` deletion is confirmed, clean it with ` + "`git syspec mark --remove <spec>`" + ` or ` + "`--remove-missing`" + ` instead of hand-editing ` + "`.syspec.json`" + `) or before running ` + "`git syspec propose <spec> [file]`" + ` (supports piped stdin, auto-injects ` + "`repo:`" + ` YAML frontmatter on ` + "`--new`" + ` under ` + "`this-repo`" + ` scope, and ` + "`--create-pr`" + ` pushes automatically).
   - After spec PRs are merged, run ` + "`git syspec sync`" + ` to advance ` + "`resolvedCommit`" + `, prune merged local proposal artifacts, and commit ` + "`.syspec.json`" + ` automatically.
3. **Task Closure:**
   - Commit code changes first and verify ` + "`git commit`" + ` was not blocked or altered by local hooks (` + "`HOOK_INTERRUPTED`" + ` / ` + "`COMMIT_FAILED`" + `).
   - Run ` + "`git syspec mark <spec> --json`" + ` (or bare ` + "`git syspec mark --json`" + ` to mark active ` + "`BUILDING`" + ` specs on the current branch; defaults to latest code commit, ` + "`--files-mode merge`" + `, and auto-commits ` + "`.syspec.json`" + ` in an isolated commit; pass ` + "`--no-commit`" + ` or ` + "`--stage`" + ` to opt out).
   - Never run untracked ` + "`git commit --amend`" + ` on a marked commit.
` + EndMarker
}

// StandardTemplate returns an AAIF-aligned 5-section AGENTS.md skeleton in English
// paired with the managed git-syspec block. Used only when creating a new file with --template standard.
func StandardTemplate() string {
	return `# AGENTS.md

## 1. Setup & Build Commands
- Document exact install, build, and local run commands here (omit redundant README prose).

## 2. Testing, Verification & Retry Limits
- Run unit tests: ` + "`<command>`" + `
- Run targeted test: ` + "`<command>`" + `
- **Anti-loop rule:** If tests fail, inspect the stack trace, fix root causes, and retry at most 2 times before stopping to ask a human.

## 3. Architecture & Module Boundaries
- Document directory ownership, allowed dependency directions, and architectural boundaries that cannot be guessed from syntax alone.

## 4. Code Quality & Security Constraints
- List hard invariants (forbidden dependencies, error handling contract, atomic I/O, secret handling, cross-OS rules).

## 5. Git Workflow, Commit Style & Change Size
- Use Conventional Commits: ` + "`<type>(<scope>): <imperative summary>`" + ` (<= 72 chars, imperative English, no trailing period).
- Keep commits atomic (one logical change per commit); avoid mixing unrelated refactors with feature work.
- Never force-push published history, bypass hooks (` + "`--no-verify`" + `), or run destructive Git commands (` + "`git reset --hard`" + `, ` + "`git clean -fd`" + `) without explicit user confirmation.

` + DefaultBlock() + "\n"
}

// InspectMarkers checks marker integrity on the auto-resolved agent instructions file.
func InspectMarkers(repoTopLevel string) (bool, bool, error) {
	present, ambiguous, _, err := InspectMarkersForFile(repoTopLevel, "")
	return present, ambiguous, err
}

// InspectMarkersForFile checks marker integrity on the resolved agent file.
// Returns (present, ambiguous, resolvedRelPath, error).
func InspectMarkersForFile(repoTopLevel, configuredAgentFile string) (bool, bool, string, error) {
	absPath, relPath, err := ResolveFilePath(repoTopLevel, configuredAgentFile)
	if err != nil {
		return false, false, configuredAgentFile, err
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, relPath, nil
		}
		return false, false, relPath, err
	}
	_, _, state := locateMarkers(string(raw))
	switch state {
	case markersValid:
		return true, false, relPath, nil
	case markersNone:
		return false, false, relPath, nil
	default:
		return false, true, relPath, nil
	}
}

// Inject idempotently creates or updates the syspec managed block using default options.
func Inject(repoTopLevel string) (InjectResult, error) {
	return InjectWithOptions(repoTopLevel, InjectOptions{})
}

// InjectWithOptions idempotently creates or updates the syspec managed block in the resolved
// agent instructions file (AGENTS.md by default, legacy AGENT.md fallback, or explicit AgentFile).
// Returns AGENT_MARKERS_AMBIGUOUS without overwriting if markers are duplicated, unclosed, or reversed.
func InjectWithOptions(repoTopLevel string, opts InjectOptions) (InjectResult, error) {
	tmpl := strings.ToLower(strings.TrimSpace(opts.Template))
	if tmpl == "" {
		tmpl = TemplateNone
	}
	if tmpl != TemplateNone && tmpl != TemplateStandard {
		return InjectResult{}, errs.New(errs.ErrInvalidArgument, "--template must be 'none' or 'standard'")
	}

	absPath, relPath, err := ResolveFilePath(repoTopLevel, opts.AgentFile)
	if err != nil {
		return InjectResult{}, err
	}
	block := DefaultBlock()

	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			var content string
			if tmpl == TemplateStandard {
				content = StandardTemplate()
			} else {
				content = "# AGENTS.md\n\n" + block + "\n"
			}
			if wErr := lock.WriteFileAtomic(absPath, []byte(content), 0644); wErr != nil {
				return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed writing "+relPath, wErr)
			}
			return InjectResult{Path: absPath, RelPath: relPath, Action: "created"}, nil
		}
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed reading "+relPath, err)
	}

	orig := string(raw)
	startIdx, endIdx, state := locateMarkers(orig)

	var updated string
	var action string

	switch state {
	case markersAmbiguous:
		return InjectResult{}, errs.New(errs.ErrAgentMarkersAmbiguous, relPath+" contains ambiguous, duplicated, unclosed, or out-of-order syspec:start/syspec:end markers; refusing to overwrite").
			WithDetails(map[string]any{"path": absPath, "agentFile": relPath})
	case markersNone:
		trimmed := strings.TrimRight(orig, "\r\n")
		if trimmed == "" {
			updated = block + "\n"
		} else {
			updated = trimmed + "\n\n" + block + "\n"
		}
		action = "appended"
	case markersValid:
		updated = orig[:startIdx] + block + orig[endIdx:]
		if updated == orig {
			return InjectResult{Path: absPath, RelPath: relPath, Action: "unchanged"}, nil
		}
		action = "updated"
	}

	if err := lock.WriteFileAtomic(absPath, []byte(updated), 0644); err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed updating "+relPath+" atomically", err)
	}
	return InjectResult{Path: absPath, RelPath: relPath, Action: action}, nil
}

type markerState int

const (
	markersNone markerState = iota
	markersValid
	markersAmbiguous
)

// locateMarkers finds exact byte offsets [startIdx, endExclusive) of the managed block.
func locateMarkers(content string) (int, int, markerState) {
	startOffsets := findAllMarkerSpans(content, "syspec:start")
	endOffsets := findAllMarkerSpans(content, "syspec:end")

	if len(startOffsets) == 0 && len(endOffsets) == 0 {
		return -1, -1, markersNone
	}
	if len(startOffsets) != 1 || len(endOffsets) != 1 {
		return -1, -1, markersAmbiguous
	}
	if startOffsets[0].end > endOffsets[0].start {
		return -1, -1, markersAmbiguous
	}
	return startOffsets[0].start, endOffsets[0].end, markersValid
}

type span struct {
	start int
	end   int
}

func findAllMarkerSpans(content, token string) []span {
	var spans []span
	offset := 0
	for {
		idx := strings.Index(content[offset:], token)
		if idx < 0 {
			break
		}
		absIdx := offset + idx
		lineStart := strings.LastIndex(content[:absIdx], "\n") + 1
		lineEndRel := strings.Index(content[absIdx:], "\n")
		lineEnd := len(content)
		if lineEndRel >= 0 {
			lineEnd = absIdx + lineEndRel
		}
		line := content[lineStart:lineEnd]
		cStart := strings.Index(line, "<!--")
		cEnd := strings.Index(line, "-->")
		if cStart >= 0 && cEnd >= 0 && cStart < cEnd {
			spans = append(spans, span{
				start: lineStart + cStart,
				end:   lineStart + cEnd + len("-->"),
			})
		} else {
			spans = append(spans, span{
				start: absIdx,
				end:   absIdx + len(token),
			})
		}
		offset = absIdx + len(token)
	}
	return spans
}
