package agentmd

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

const (
	PresetAAIF     = "aaif"
	PresetClaude   = "claude"
	PresetCopilot  = "copilot"
	PresetCursor   = "cursor"
	PresetWindsurf = "windsurf"
	PresetAll      = "all"
)

// PresetSpec maps a named coding-agent preset to its canonical file path and initial framing.
type PresetSpec struct {
	Name        string
	RelPath     string
	IsPrimary   bool
	Frontmatter string
	Title       string
}

var presetCatalog = map[string]PresetSpec{
	PresetAAIF: {
		Name:      PresetAAIF,
		RelPath:   "AGENTS.md",
		IsPrimary: true,
		Title:     "# AGENTS.md",
	},
	PresetClaude: {
		Name:    PresetClaude,
		RelPath: "CLAUDE.md",
		Title:   "# CLAUDE.md",
	},
	PresetCopilot: {
		Name:    PresetCopilot,
		RelPath: ".github/copilot-instructions.md",
		Title:   "# GitHub Copilot Instructions",
	},
	PresetCursor: {
		Name:    PresetCursor,
		RelPath: ".cursor/rules/git-syspec.mdc",
		Frontmatter: `---
description: Operational protocol for git-syspec specification synchronization and anti-loop guards
alwaysApply: true
---`,
	},
	PresetWindsurf: {
		Name:    PresetWindsurf,
		RelPath: ".windsurf/rules/git-syspec.md",
		Title:   "# Windsurf Rules — git-syspec",
	},
}

// ExpandPresets validates and expands preset names (including "all") into deterministic PresetSpecs.
func ExpandPresets(rawPresets []string) ([]PresetSpec, error) {
	seen := make(map[string]struct{})
	var names []string
	add := func(name string) {
		if _, dup := seen[name]; !dup {
			seen[name] = struct{}{}
			names = append(names, name)
		}
	}

	for _, raw := range rawPresets {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if p == PresetAll {
			for _, n := range []string{PresetAAIF, PresetClaude, PresetCopilot, PresetCursor, PresetWindsurf} {
				add(n)
			}
			continue
		}
		if _, ok := presetCatalog[p]; !ok {
			return nil, errs.New(errs.ErrInvalidArgument, "unknown --agent-preset: "+raw+" (expected aaif, claude, copilot, cursor, windsurf, or all)")
		}
		add(p)
	}

	// Deterministic ordering: aaif first if present, then alphabetical by preset name
	sort.Slice(names, func(i, j int) bool {
		if names[i] == PresetAAIF {
			return true
		}
		if names[j] == PresetAAIF {
			return false
		}
		return names[i] < names[j]
	})

	out := make([]PresetSpec, 0, len(names))
	for _, n := range names {
		out = append(out, presetCatalog[n])
	}
	return out, nil
}

// AdapterBlock returns the compact Single-Source-of-Truth managed block for non-AAIF presets.
func AdapterBlock() string {
	return StartMarker + `
## git-syspec Agent Adapter

Follow ` + "`AGENTS.md`" + ` as the single source of truth for repository rules and architecture.

- **Task Start:** Run ` + "`git syspec drift --json`" + ` (remote hubs default to ` + "`this-repo`" + ` scope) and ` + "`git syspec diff`" + `/` + "`show <spec>`" + ` for drifted or ` + "`UNKNOWN`" + ` specs. Respect ` + "`targetRepos`" + ` and specs in ` + "`BUILDING`" + ` status owned by another team member.
- **Anti-Loop Guards:** Check ` + "`openProposals`" + ` in ` + "`drift --json`" + ` before proposing updates; never silently mutate ` + "`pinnedRef`" + ` mid-task; ask for human confirmation on structural anomalies (` + "`SPEC_REMOVED`" + `, ` + "`COMMIT_ORPHANED`" + `, ` + "`REF_DIVERGED`" + `, ` + "`FILTER_CHANGED`" + `) or before ` + "`git syspec propose <spec> [file]`" + `.
- **Task Closure:** Commit code first, then run ` + "`git syspec mark <spec> --json`" + ` (or bare ` + "`git syspec mark --json`" + ` after ` + "`start`" + `; defaults to latest code commit, ` + "`--files-mode merge`" + `, and auto-commits ` + "`.syspec.json`" + ` separately; pass ` + "`--no-commit`" + `/` + "`--stage`" + ` to opt out). Never ` + "`git commit --amend`" + ` a marked commit.
` + EndMarker
}

// InjectPreset creates or idempotently updates a single preset file while preserving any user
// content and YAML frontmatter outside <!-- syspec:start --> ... <!-- syspec:end -->.
func InjectPreset(repoTopLevel string, preset PresetSpec, explicitPrimary string, template string) (InjectResult, error) {
	if preset.IsPrimary {
		return InjectWithOptions(repoTopLevel, InjectOptions{
			AgentFile: explicitPrimary,
			Template:  template,
		})
	}

	normRel, err := security.NormalizeSpecPath(repoTopLevel, preset.RelPath)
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

	block := AdapterBlock()
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			var content string
			if preset.Frontmatter != "" {
				content = preset.Frontmatter + "\n\n" + block + "\n"
			} else if preset.Title != "" {
				content = preset.Title + "\n\n" + block + "\n"
			} else {
				content = block + "\n"
			}
			if wErr := lock.WriteFileAtomic(absPath, []byte(content), 0644); wErr != nil {
				return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed writing "+normRel, wErr)
			}
			return InjectResult{Path: absPath, RelPath: normRel, Action: "created"}, nil
		}
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed reading "+normRel, err)
	}

	orig := string(raw)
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
			if preset.Frontmatter != "" {
				updated = preset.Frontmatter + "\n\n" + block + "\n"
			} else {
				updated = block + "\n"
			}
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

// InjectPresets injects all requested presets plus ensures the primary AGENTS.md result is returned.
func InjectPresets(repoTopLevel string, rawPresets []string, explicitPrimary string, template string) (InjectResult, []InjectResult, []string, error) {
	presets, err := ExpandPresets(rawPresets)
	if err != nil {
		return InjectResult{}, nil, nil, err
	}

	results := make([]InjectResult, 0, len(presets))
	relPaths := make([]string, 0, len(presets))
	var primary InjectResult
	hasPrimary := false

	for _, ps := range presets {
		r, iErr := InjectPreset(repoTopLevel, ps, explicitPrimary, template)
		if iErr != nil {
			return InjectResult{}, nil, nil, iErr
		}
		results = append(results, r)
		relPaths = append(relPaths, r.RelPath)
		if ps.IsPrimary {
			primary = r
			hasPrimary = true
		}
	}

	if !hasPrimary {
		// Always return primary AGENTS.md result for backward compatibility in init --json
		pRes, pErr := InjectWithOptions(repoTopLevel, InjectOptions{
			AgentFile: explicitPrimary,
			Template:  template,
		})
		if pErr != nil {
			return InjectResult{}, nil, nil, pErr
		}
		primary = pRes
		results = append([]InjectResult{pRes}, results...)
		relPaths = append([]string{pRes.RelPath}, relPaths...)
	}

	sort.Strings(relPaths)
	return primary, results, relPaths, nil
}
