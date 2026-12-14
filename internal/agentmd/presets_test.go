package agentmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestInjectPresetsAllAndCursorFrontmatterPreservation(t *testing.T) {
	dir := t.TempDir()

	primary, results, relPaths, err := InjectPresets(dir, []string{"all"}, "", TemplateStandard)
	if err != nil {
		t.Fatalf("InjectPresets all failed: %v", err)
	}
	if primary.RelPath != "AGENTS.md" || primary.Action != "created" {
		t.Fatalf("unexpected primary result: %+v", primary)
	}
	if len(results) != 5 || len(relPaths) != 5 {
		t.Fatalf("expected 5 presets, got results=%d relPaths=%v", len(results), relPaths)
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
