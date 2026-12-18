package agentmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// MCPConfigTarget describes a tool-specific project-local MCP JSON config file.
type MCPConfigTarget struct {
	RelPath          string // e.g. ".vscode/mcp.json", ".omp/mcp.json", ".mcp.json", ".cursor/mcp.json"
	RootKey          string // "servers" (VS Code) or "mcpServers" (Claude, Cursor, OMP)
	IncludeTypeStdio bool   // true for VS Code `.vscode/mcp.json`
}

// InjectMCPConfig non-destructively creates or merges the "git-syspec" MCP server entry
// into target.RelPath without disturbing other configured servers or top-level keys.
func InjectMCPConfig(repoTopLevel string, target MCPConfigTarget) (InjectResult, error) {
	normRel, err := security.NormalizeSpecPath(repoTopLevel, target.RelPath)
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

	rootKey := strings.TrimSpace(target.RootKey)
	if rootKey == "" {
		rootKey = "mcpServers"
	}

	desiredEntry := map[string]any{
		"command": "git-syspec",
		"args":    []any{"mcp"},
	}
	if target.IncludeTypeStdio {
		desiredEntry["type"] = "stdio"
	}

	root := make(map[string]any)
	existed := false
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed reading "+normRel, err)
		}
	} else {
		existed = true
		if len(strings.TrimSpace(string(raw))) > 0 {
			if uErr := json.Unmarshal(raw, &root); uErr != nil {
				return InjectResult{}, errs.Wrap(errs.ErrConfigCorrupted, normRel+" contains invalid JSON; refusing to overwrite", uErr)
			}
		}
	}

	var servers map[string]any
	if existingRaw, ok := root[rootKey]; ok && existingRaw != nil {
		existingMap, ok := existingRaw.(map[string]any)
		if !ok {
			return InjectResult{}, errs.New(errs.ErrConfigCorrupted, normRel+" has non-object '"+rootKey+"' field; refusing to overwrite")
		}
		servers = existingMap
	} else {
		servers = make(map[string]any)
		root[rootKey] = servers
	}

	if curEntry, exists := servers["git-syspec"]; exists && reflect.DeepEqual(curEntry, desiredEntry) {
		return InjectResult{Path: absPath, RelPath: normRel, Action: "unchanged"}, nil
	}

	servers["git-syspec"] = desiredEntry
	outBytes, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed encoding "+normRel, err)
	}
	outBytes = append(outBytes, '\n')

	if err := lock.WriteFileAtomic(absPath, outBytes, 0644); err != nil {
		return InjectResult{}, errs.Wrap(errs.ErrInternal, "failed writing "+normRel+" atomically", err)
	}

	action := "created"
	if existed {
		action = "updated"
	}
	return InjectResult{Path: absPath, RelPath: normRel, Action: action}, nil
}

// InjectMCPConfigsForPresets non-destructively writes MCP configuration files for the
// selected presets (deduplicated and sorted). If no preset declares a project-local MCP
// file (e.g. bare `git syspec init --mcp`), falls back to `.mcp.json`.
func InjectMCPConfigsForPresets(repoTopLevel string, presets []PresetSpec) ([]InjectResult, error) {
	byPath := make(map[string]MCPConfigTarget)
	for _, ps := range presets {
		if ps.MCPConfigPath == "" {
			continue
		}
		if _, dup := byPath[ps.MCPConfigPath]; !dup {
			byPath[ps.MCPConfigPath] = MCPConfigTarget{
				RelPath:          ps.MCPConfigPath,
				RootKey:          ps.MCPSchemaKey,
				IncludeTypeStdio: ps.MCPSchemaKey == "servers",
			}
		}
	}
	if len(byPath) == 0 {
		byPath[".mcp.json"] = MCPConfigTarget{
			RelPath: ".mcp.json",
			RootKey: "mcpServers",
		}
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	results := make([]InjectResult, 0, len(paths))
	for _, p := range paths {
		r, err := InjectMCPConfig(repoTopLevel, byPath[p])
		if err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}
