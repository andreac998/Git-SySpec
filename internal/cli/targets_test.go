package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/config"
)

func TestIsRemoteURLAndClassifyInitTarget(t *testing.T) {
	tmp := t.TempDir()

	// Create a bare-looking dir inside tmp to verify bare repo detection
	bareDir := filepath.Join(tmp, "bare-specs")
	if err := os.MkdirAll(filepath.Join(bareDir, "objects"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bareDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		target   string
		wantMode string
		wantURL  bool
	}{
		{"https://github.com/org/specs.git", config.ModeRemote, true},
		{"ssh://git@github.com/org/specs.git", config.ModeRemote, true},
		{"git@github.com:org/specs.git", config.ModeRemote, true},
		{"file:///tmp/specs.git", config.ModeRemote, true},
		{"../sibling-specs", config.ModeRemote, false},
		{"local-specs.git", config.ModeRemote, false},
		{bareDir, config.ModeRemote, false},
		{"bare-specs", config.ModeRemote, false},
		{".specs", config.ModeEmbedded, false},
		{"docs/specs", config.ModeEmbedded, false},
	}

	for _, tc := range cases {
		if gotURL := IsRemoteURL(tc.target); gotURL != tc.wantURL {
			t.Errorf("IsRemoteURL(%q) = %v, want %v", tc.target, gotURL, tc.wantURL)
		}
		if gotMode := ClassifyInitTarget(tmp, tc.target); gotMode != tc.wantMode {
			t.Errorf("ClassifyInitTarget(%q) = %q, want %q", tc.target, gotMode, tc.wantMode)
		}
	}
}

func TestResolveConfigCommitMode(t *testing.T) {
	// Default: auto-commit enabled when HEAD is born
	cc, st, err := ResolveConfigCommitMode(false, false, false, false)
	if err != nil || !cc || st {
		t.Fatalf("default born HEAD: got (%v, %v, %v), want (true, false, nil)", cc, st, err)
	}

	// Default on unborn HEAD: skip auto-commit cleanly
	cc, st, err = ResolveConfigCommitMode(false, false, false, true)
	if err != nil || cc || st {
		t.Fatalf("default unborn HEAD: got (%v, %v, %v), want (false, false, nil)", cc, st, err)
	}

	// --stage disables auto-commit
	cc, st, err = ResolveConfigCommitMode(false, true, false, false)
	if err != nil || cc || !st {
		t.Fatalf("--stage: got (%v, %v, %v), want (false, true, nil)", cc, st, err)
	}

	// --no-commit disables auto-commit
	cc, st, err = ResolveConfigCommitMode(false, false, true, false)
	if err != nil || cc || st {
		t.Fatalf("--no-commit: got (%v, %v, %v), want (false, false, nil)", cc, st, err)
	}

	// Conflicting flags error cleanly
	if _, _, err := ResolveConfigCommitMode(true, false, true, false); err == nil {
		t.Fatal("expected error combining --commit-config and --no-commit")
	}
	if _, _, err := ResolveConfigCommitMode(true, true, false, false); err == nil {
		t.Fatal("expected error combining --commit-config and --stage")
	}
}
