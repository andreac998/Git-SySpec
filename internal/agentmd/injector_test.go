package agentmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestInjectIdempotentAndAmbiguousMarkers(t *testing.T) {
	dir := t.TempDir()

	// 1. Creates AGENTS.md by default when missing (AAIF standard)
	res, err := Inject(dir)
	if err != nil || res.Action != "created" || res.RelPath != PrimaryFileName {
		t.Fatalf("expected created AGENTS.md, got %+v err=%v", res, err)
	}

	// 2. Second run is unchanged (idempotent)
	res, err = Inject(dir)
	if err != nil || res.Action != "unchanged" {
		t.Fatalf("expected unchanged, got %+v err=%v", res, err)
	}

	// 3. Replaces only interval between markers, preserving user content
	p := filepath.Join(dir, PrimaryFileName)
	custom := "# Custom Header\n\n" + StartMarker + "\nold block\n" + EndMarker + "\n\n## Custom Footer\n"
	if err := os.WriteFile(p, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	res, err = Inject(dir)
	if err != nil || res.Action != "updated" {
		t.Fatalf("expected updated, got %+v err=%v", res, err)
	}
	updatedRaw, _ := os.ReadFile(p)
	updated := string(updatedRaw)
	if !strings.Contains(updated, "# Custom Header") || !strings.Contains(updated, "## Custom Footer") {
		t.Fatalf("user content outside markers was lost: %s", updated)
	}
	if strings.Contains(updated, "old block") {
		t.Fatalf("old block was not replaced")
	}

	// 4. Appends cleanly when AGENTS.md exists without markers
	noMarkers := "# Existing Rules\nKeep tests green.\n"
	if err := os.WriteFile(p, []byte(noMarkers), 0644); err != nil {
		t.Fatal(err)
	}
	res, err = Inject(dir)
	if err != nil || res.Action != "appended" {
		t.Fatalf("expected appended, got %+v err=%v", res, err)
	}

	// 5. Ambiguous markers (duplicated / unclosed / reversed) fail WITHOUT overwriting
	ambiguousCases := []string{
		StartMarker + "\nonly start\n",
		EndMarker + "\nreversed\n" + StartMarker + "\n",
		StartMarker + "\na\n" + EndMarker + "\n" + StartMarker + "\nb\n" + EndMarker + "\n",
	}
	for _, bad := range ambiguousCases {
		if err := os.WriteFile(p, []byte(bad), 0644); err != nil {
			t.Fatal(err)
		}
		_, err := Inject(dir)
		ae, ok := errs.As(err)
		if !ok || ae.Code != errs.ErrAgentMarkersAmbiguous {
			t.Fatalf("expected AGENT_MARKERS_AMBIGUOUS, got %v", err)
		}
		after, _ := os.ReadFile(p)
		if string(after) != bad {
			t.Fatalf("ambiguous AGENTS.md was overwritten!")
		}
	}
}

func TestLegacyFallbackExplicitFileAndStandardTemplate(t *testing.T) {
	// 1. Legacy AGENT.md fallback when AGENTS.md does not exist
	legacyDir := t.TempDir()
	legacyPath := filepath.Join(legacyDir, LegacyFileName)
	if err := os.WriteFile(legacyPath, []byte("# Legacy Instructions\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := Inject(legacyDir)
	if err != nil || res.RelPath != LegacyFileName || res.Action != "appended" {
		t.Fatalf("expected legacy AGENT.md fallback append, got %+v err=%v", res, err)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, PrimaryFileName)); !os.IsNotExist(err) {
		t.Fatalf("should not create AGENTS.md when falling back to legacy AGENT.md")
	}
	present, ambiguous, rel, err := InspectMarkersForFile(legacyDir, "")
	if err != nil || !present || ambiguous || rel != LegacyFileName {
		t.Fatalf("InspectMarkersForFile legacy failed: present=%v amb=%v rel=%q err=%v", present, ambiguous, rel, err)
	}

	// 2. Explicit --agent-file override and PATH_OUT_OF_BOUNDS rejection
	customDir := t.TempDir()
	res, err = InjectWithOptions(customDir, InjectOptions{
		AgentFile: "docs/AGENTS.md",
		Template:  TemplateStandard,
	})
	if err != nil || res.RelPath != "docs/AGENTS.md" || res.Action != "created" {
		t.Fatalf("explicit agentFile + standard template failed: %+v err=%v", res, err)
	}
	raw, _ := os.ReadFile(filepath.Join(customDir, "docs", "AGENTS.md"))
	for _, want := range []string{"## 1. Setup & Build Commands", "## 5. Git Workflow, Commit Style & Change Size", StartMarker, EndMarker} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("standard template missing %q:\n%s", want, string(raw))
		}
	}

	// Re-running with --template standard on an existing custom file must NOT overwrite user sections
	customContent := "# My Custom Rules\nKeep it simple.\n"
	_ = os.WriteFile(filepath.Join(customDir, "docs", "AGENTS.md"), []byte(customContent), 0644)
	res, err = InjectWithOptions(customDir, InjectOptions{
		AgentFile: "docs/AGENTS.md",
		Template:  TemplateStandard,
	})
	if err != nil || res.Action != "appended" {
		t.Fatalf("expected non-destructive append on existing file with --template standard, got %+v err=%v", res, err)
	}
	raw2, _ := os.ReadFile(filepath.Join(customDir, "docs", "AGENTS.md"))
	if !strings.Contains(string(raw2), "# My Custom Rules") || strings.Contains(string(raw2), "## 1. Setup & Build Commands") {
		t.Fatalf("--template standard overwrote existing user content: %s", string(raw2))
	}

	// Out-of-bounds --agent-file must fail with PATH_OUT_OF_BOUNDS
	_, err = InjectWithOptions(customDir, InjectOptions{AgentFile: "../outside.md"})
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS, got %v", err)
	}

	// Invalid --template must fail with INVALID_ARGUMENT
	_, err = InjectWithOptions(customDir, InjectOptions{Template: "unknown"})
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for bad template, got %v", err)
	}
}
