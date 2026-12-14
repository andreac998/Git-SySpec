package agentmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
)

const (
	FileName    = "AGENT.md"
	StartMarker = "<!-- syspec:start -->"
	EndMarker   = "<!-- syspec:end -->"
)

// DefaultBlock returns the managed operational directive block injected into AGENT.md.
func DefaultBlock() string {
	return StartMarker + `
## git-syspec Operational Protocol

This repository uses ` + "`git-syspec`" + ` to keep code synchronized with canonical specifications (` + "`.syspec.json`" + `).

1. **Task Start:** Always run ` + "`git syspec drift --json`" + ` before editing code. Do not silently mutate the pinned specification ref mid-task.
2. **Drift Handling & Cross-Session Anti-Loop:**
   - Read updated specifications when ` + "`SPEC_DRIFT`" + ` is reported.
   - Treat ` + "`CODE_SHIFTED`" + `, ` + "`REVERTED_COMMIT`" + `, and ` + "`UNMERGED_COMMIT`" + ` as heuristic/informational signals to evaluate, not automatic blockers.
   - Inspect ` + "`openProposals`" + ` in ` + "`drift --json`" + ` before opening a proposal so already-pending proposals are not duplicated across sessions.
   - Ask the developer for confirmation on structural anomalies (` + "`SPEC_REMOVED`" + `, ` + "`COMMIT_ORPHANED`" + `, ` + "`REF_DIVERGED`" + `, ` + "`FILTER_CHANGED`" + `) or before running ` + "`git syspec propose`" + `.
3. **Task Closure:**
   - Commit the code changes first (` + "`<commit-sha>`" + `) and verify that ` + "`git commit`" + ` was not blocked or altered by local hooks (` + "`HOOK_INTERRUPTED`" + ` / ` + "`COMMIT_FAILED`" + `).
   - Run ` + "`git syspec mark --spec <specPath> --commit <commit-sha> --stage --json`" + `.
   - If ` + "`configDirty: true`" + `, complete the commit of ` + "`.syspec.json`" + `. Never run untracked ` + "`git commit --amend`" + ` on a marked commit.
` + EndMarker
}

// InjectResult summarizes how AGENT.md was updated.
type InjectResult struct {
	Path   string `json:"path"`
	Action string `json:"action"` // "created", "appended", "updated", "unchanged"
}

// InspectMarkers checks AGENT.md marker integrity.
// Returns (present, ambiguous, error).
func InspectMarkers(repoTopLevel string) (bool, bool, error) {
	p := filepath.Join(repoTopLevel, FileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	_, _, state := locateMarkers(string(raw))
	switch state {
	case markersValid:
		return true, false, nil
	case markersNone:
		return false, false, nil
	default:
		return false, true, nil
	}
}

// Inject idempotently creates or updates the syspec managed block in AGENT.md.
// Returns AGENT_MARKERS_AMBIGUOUS without overwriting if markers are duplicated,
// unclosed, or reversed.
func Inject(repoTopLevel string) (InjectResult, error) {
	p := filepath.Join(repoTopLevel, FileName)
	block := DefaultBlock()

	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			content := "# Agent Instructions\n\n" + block + "\n"
			if wErr := lock.WriteFileAtomic(p, []byte(content), 0644); wErr != nil {
				return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed writing AGENT.md", wErr)
			}
			return InjectResult{Path: p, Action: "created"}, nil
		}
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed reading AGENT.md", err)
	}

	orig := string(raw)
	startIdx, endIdx, state := locateMarkers(orig)

	var updated string
	var action string

	switch state {
	case markersAmbiguous:
		return InjectResult{}, errs.New(errs.ErrAgentMarkersAmbiguous, "AGENT.md contains ambiguous, duplicated, unclosed, or out-of-order syspec:start/syspec:end markers; refusing to overwrite").
			WithDetails(map[string]any{"path": p})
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
			return InjectResult{Path: p, Action: "unchanged"}, nil
		}
		action = "updated"
	}

	if err := lock.WriteFileAtomic(p, []byte(updated), 0644); err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed updating AGENT.md atomically", err)
	}
	return InjectResult{Path: p, Action: action}, nil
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
		// Expand to surrounding HTML comment <!-- ... --> if present on the same line.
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
