package agentmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestCanonicalSkillMatchesRepoFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "skills", "git-syspec", "SKILL.md"))
	if err != nil {
		t.Fatalf("failed reading repo skills/git-syspec/SKILL.md: %v", err)
	}
	diskNorm := strings.ReplaceAll(string(raw), "\r\n", "\n")
	want := CanonicalSkillMarkdown()
	if diskNorm != want {
		t.Fatalf("internal/agentmd.CanonicalSkillMarkdown() drifted from skills/git-syspec/SKILL.md!\n--- disk len=%d, embedded len=%d ---", len(diskNorm), len(want))
	}
}

func TestInjectPresetsAllAndCursorFrontmatterPreservation(t *testing.T) {
	dir := t.TempDir()

	primary, results, relPaths, err := InjectPresets(dir, []string{"all"}, "", TemplateStandard)
	if err != nil {
		t.Fatalf("InjectPresets all failed: %v", err)
	}
	if primary.RelPath != "AGENTS.md" || primary.Action != "created" {
		t.Fatalf("unexpected primary result: %+v", primary)
	}
	expectedPaths := []string{
		".agents/rules/git-syspec.md",
		".agents/skills/git-syspec/SKILL.md",
		".claude/skills/git-syspec/SKILL.md",
		".cursor/rules/git-syspec.mdc",
		".github/copilot-instructions.md",
		".github/skills/git-syspec/SKILL.md",
		".omp/rules/git-syspec.md",
		".omp/skills/git-syspec/SKILL.md",
		".pi/skills/git-syspec/SKILL.md",
		".windsurf/rules/git-syspec.md",
		"AGENTS.md",
		"CLAUDE.md",
	}
	if len(results) != len(expectedPaths) || len(relPaths) != len(expectedPaths) {
		t.Fatalf("expected %d deduplicated rule+skill files, got results=%d relPaths=%v", len(expectedPaths), len(results), relPaths)
	}
	for i, want := range expectedPaths {
		if relPaths[i] != want {
			t.Fatalf("relPaths[%d] = %q, want %q (all=%v)", i, relPaths[i], want, relPaths)
		}
	}

	// Verify Antigravity always_on frontmatter
	agyRaw, err := os.ReadFile(filepath.Join(dir, ".agents", "rules", "git-syspec.md"))
	if err != nil {
		t.Fatalf("missing antigravity rule file: %v", err)
	}
	if !strings.Contains(string(agyRaw), "trigger: always_on") || !strings.Contains(string(agyRaw), StartMarker) {
		t.Fatalf("unexpected antigravity rule content:\n%s", string(agyRaw))
	}

	// Verify Cursor .mdc frontmatter exists
	cursorPath := filepath.Join(dir, ".cursor", "rules", "git-syspec.mdc")
	raw, err := os.ReadFile(cursorPath)
	if err != nil {
		t.Fatalf("missing cursor rule file: %v", err)
	}
	if !strings.Contains(string(raw), "alwaysApply: true") || !strings.Contains(string(raw), StartMarker) {
		t.Fatalf("unexpected cursor .mdc content:\n%s", string(raw))
	}

	// Customize Cursor frontmatter + user text outside markers, re-run InjectPresets -> preserved!
	custom := "---\ndescription: Custom team rule\nalwaysApply: false\nglobs: **/*.go\n---\n\nUser note.\n\n" + StartMarker + "\nold\n" + EndMarker + "\n"
	if err := os.WriteFile(cursorPath, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	_, results2, _, err := InjectPresets(dir, []string{"cursor"}, "", TemplateNone)
	if err != nil {
		t.Fatalf("re-inject cursor failed: %v", err)
	}
	raw2, err := os.ReadFile(cursorPath)
	if err != nil {
		t.Fatal(err)
	}
	s2 := string(raw2)
	if !strings.Contains(s2, "description: Custom team rule") || !strings.Contains(s2, "User note.") || !strings.Contains(s2, "AGENTS.md") {
		t.Fatalf("custom frontmatter/content not preserved:\n%s", s2)
	}

	// Idempotent third run -> unchanged
	_, results3, _, err := InjectPresets(dir, []string{"cursor"}, "", TemplateNone)
	if err != nil {
		t.Fatalf("idempotent cursor inject failed: %v", err)
	}
	for _, r := range results3 {
		if r.RelPath == ".cursor/rules/git-syspec.mdc" && r.Action != "unchanged" {
			t.Fatalf("expected unchanged on idempotent run, got %+v (prev=%+v)", r, results2)
		}
	}

	// Ambiguous markers must fail with AGENT_MARKERS_AMBIGUOUS without overwriting
	copilotPath := filepath.Join(dir, ".github", "copilot-instructions.md")
	badContent := StartMarker + "\n" + StartMarker + "\n" + EndMarker + "\n"
	if err := os.WriteFile(copilotPath, []byte(badContent), 0644); err != nil {
		t.Fatal(err)
	}
	_, _, _, err = InjectPresets(dir, []string{"copilot"}, "", TemplateNone)
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrAgentMarkersAmbiguous {
		t.Fatalf("expected AGENT_MARKERS_AMBIGUOUS, got %v", err)
	}
	afterBad, _ := os.ReadFile(copilotPath)
	if string(afterBad) != badContent {
		t.Fatalf("ambiguous file was mutated!")
	}

	// Unknown preset -> INVALID_ARGUMENT
	_, _, _, err = InjectPresets(dir, []string{"nonexistent"}, "", TemplateNone)
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for unknown preset, got %v", err)
	}
}

func TestDetectAutoPresetsAndSkillPreservation(t *testing.T) {
	dir := t.TempDir()

	// Empty repo -> auto falls back to aaif
	if got := DetectAutoPresets(dir); len(got) != 1 || got[0] != PresetAAIF {
		t.Fatalf("expected [aaif] on empty repo, got %v", got)
	}

	// Create .pi/ and .omp/ directories -> auto detects pi and omp (not cursor/claude)
	if err := os.MkdirAll(filepath.Join(dir, ".pi"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".omp"), 0755); err != nil {
		t.Fatal(err)
	}

	_, _, relPaths, err := InjectPresets(dir, []string{"auto"}, "", TemplateNone)
	if err != nil {
		t.Fatalf("InjectPresets auto failed: %v", err)
	}
	want := []string{
		".omp/rules/git-syspec.md",
		".omp/skills/git-syspec/SKILL.md",
		".pi/skills/git-syspec/SKILL.md",
		"AGENTS.md",
	}
	if len(relPaths) != len(want) {
		t.Fatalf("expected auto relPaths=%v, got %v", want, relPaths)
	}
	for i := range want {
		if relPaths[i] != want[i] {
			t.Fatalf("relPaths[%d] = %q, want %q", i, relPaths[i], want[i])
		}
	}

	// Preserve user notes outside markers in SKILL.md on re-injection
	piSkill := filepath.Join(dir, ".pi", "skills", "git-syspec", "SKILL.md")
	customSkill := "---\nname: git-syspec\ndescription: Custom team skill\n---\n\nTeam custom header.\n\n" + StartMarker + "\nold\n" + EndMarker + "\n\nTeam custom footer.\n"
	if err := os.WriteFile(piSkill, []byte(customSkill), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := InjectSkillFile(dir, ".pi/skills/git-syspec/SKILL.md")
	if err != nil || res.Action != "updated" {
		t.Fatalf("InjectSkillFile update failed: res=%+v err=%v", res, err)
	}
	afterRaw, _ := os.ReadFile(piSkill)
	after := string(afterRaw)
	if !strings.Contains(after, "Team custom header.") || !strings.Contains(after, "Team custom footer.") || !strings.Contains(after, "git syspec drift --json") {
		t.Fatalf("expected custom skill notes preserved + managed block updated, got:\n%s", after)
	}
}

func TestInjectMCPConfigNonDestructiveMerge(t *testing.T) {
	dir := t.TempDir()

	// Pre-populate .vscode/mcp.json with another server and top-level input key
	vscodeMCP := filepath.Join(dir, ".vscode", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(vscodeMCP), 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "inputs": [{"id": "token", "type": "promptString"}],
  "servers": {
    "other-server": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "other-mcp"]
    }
  }
}
`
	if err := os.WriteFile(vscodeMCP, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	presets, err := ExpandPresetsForRepo(dir, []string{"vscode", "omp"})
	if err != nil {
		t.Fatal(err)
	}
	results, err := InjectMCPConfigsForPresets(dir, presets)
	if err != nil {
		t.Fatalf("InjectMCPConfigsForPresets failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 mcp config results (.omp/mcp.json + .vscode/mcp.json), got %+v", results)
	}

	// Verify .vscode/mcp.json preserved other-server + inputs and added git-syspec with type=stdio
	rawVS, err := os.ReadFile(vscodeMCP)
	if err != nil {
		t.Fatal(err)
	}
	var parsedVS map[string]any
	if err := json.Unmarshal(rawVS, &parsedVS); err != nil {
		t.Fatalf("invalid merged .vscode/mcp.json: %v", err)
	}
	if parsedVS["inputs"] == nil {
		t.Fatalf("top-level inputs lost in .vscode/mcp.json")
	}
	servers := parsedVS["servers"].(map[string]any)
	if servers["other-server"] == nil {
		t.Fatalf("existing other-server lost in .vscode/mcp.json")
	}
	gsEntry := servers["git-syspec"].(map[string]any)
	if gsEntry["type"] != "stdio" || gsEntry["command"] != "git-syspec" {
		t.Fatalf("unexpected git-syspec entry in .vscode/mcp.json: %+v", gsEntry)
	}

	// Verify .omp/mcp.json uses "mcpServers" schema
	rawOMP, err := os.ReadFile(filepath.Join(dir, ".omp", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsedOMP map[string]any
	if err := json.Unmarshal(rawOMP, &parsedOMP); err != nil {
		t.Fatalf("invalid .omp/mcp.json: %v", err)
	}
	ompServers := parsedOMP["mcpServers"].(map[string]any)
	if ompServers["git-syspec"] == nil {
		t.Fatalf("expected git-syspec in .omp/mcp.json, got %+v", parsedOMP)
	}

	// Idempotent second run -> unchanged
	results2, err := InjectMCPConfigsForPresets(dir, presets)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results2 {
		if r.Action != "unchanged" {
			t.Fatalf("expected unchanged on second MCP merge, got %+v", r)
		}
	}

	// Corrupted JSON must fail closed without overwriting
	badPath := filepath.Join(dir, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(badPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badPath, []byte("{ invalid json"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = InjectMCPConfig(dir, MCPConfigTarget{RelPath: ".cursor/mcp.json", RootKey: "mcpServers"})
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrConfigCorrupted {
		t.Fatalf("expected CONFIG_CORRUPTED for invalid MCP json, got %v", err)
	}
}
