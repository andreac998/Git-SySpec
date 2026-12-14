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

	// 1. Creates AGENT.md when missing
	res, err := Inject(dir)
	if err != nil || res.Action != "created" {
		t.Fatalf("expected created, got %+v err=%v", res, err)
	}

	// 2. Second run is unchanged (idempotent)
	res, err = Inject(dir)
	if err != nil || res.Action != "unchanged" {
		t.Fatalf("expected unchanged, got %+v err=%v", res, err)
	}

	// 3. Replaces only interval between markers, preserving user content
	p := filepath.Join(dir, FileName)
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

	// 4. Appends cleanly when AGENT.md exists without markers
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
			t.Fatalf("ambiguous AGENT.md was overwritten!")
		}
	}
}
