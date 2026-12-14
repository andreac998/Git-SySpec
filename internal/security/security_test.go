package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestValidateRemoteURL(t *testing.T) {
	allowed := []string{
		"https://github.com/andreac998/Git-SySpec-specs.git",
		"git@github.com:andreacozzolino/git-syspec-specs.git",
		"ssh://git@github.com/andreac998/Git-SySpec-specs.git",
		"C:/repos/specs.git",
		"/tmp/specs.git",
	}
	for _, u := range allowed {
		if err := ValidateRemoteURL(u); err != nil {
			t.Errorf("expected allowed URL %q, got error: %v", u, err)
		}
	}

	forbidden := []string{
		"https://user:secret@github.com/org/repo.git",
		"https://ghp_1234567890@github.com/org/repo.git",
		"http://admin:pass@example.com/specs.git",
		"ssh://git:password@github.com/org/repo.git",
		"git:password@github.com:org/repo.git",
		"https://github.com/org/repo.git?token=abc123",
	}
	for _, u := range forbidden {
		err := ValidateRemoteURL(u)
		if err == nil {
			t.Fatalf("expected CREDENTIALS_IN_URL_FORBIDDEN for %q, got nil", u)
		}
		ae, ok := errs.As(err)
		if !ok || ae.Code != errs.ErrCredentialsInURL {
			t.Errorf("expected %s for %q, got %v", errs.ErrCredentialsInURL, u, err)
		}
	}

	// Leading hyphen option injection must fail with INVALID_ARGUMENT
	err := ValidateRemoteURL("--upload-pack=evil")
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrInvalidArgument {
		t.Errorf("expected INVALID_ARGUMENT for hyphen-prefixed URL, got %v", err)
	}
}

func TestMaskURL(t *testing.T) {
	masked := MaskURL("https://user:supersecret@github.com/org/repo.git")
	if strings.Contains(masked, "supersecret") || strings.Contains(masked, "user:") {
		t.Fatalf("MaskURL leaked credentials: %q", masked)
	}
	if !strings.Contains(masked, "***@github.com") {
		t.Fatalf("unexpected masked URL: %q", masked)
	}
}

func TestNormalizeSpecPathAndNFC(t *testing.T) {
	// NFD "cafe\u0301.md" must normalize to NFC "caf\u00e9.md" with POSIX slashes
	got, err := NormalizeSpecPath("", `.\specs\cafe`+"\u0301"+`\../cafe`+"\u0301"+`.md`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "specs/caf\u00e9.md"
	if got != want {
		t.Fatalf("got %q (%x), want %q (%x)", got, []byte(got), want, []byte(want))
	}

	// Out of bounds traversal must fail with PATH_OUT_OF_BOUNDS
	oobCases := []string{
		"../secret.md",
		"specs/../../etc/passwd",
		"/etc/passwd",
		`C:\Windows\System32\cmd.exe`,
	}
	for _, raw := range oobCases {
		_, err := NormalizeSpecPath("", raw)
		ae, ok := errs.As(err)
		if !ok || ae.Code != errs.ErrPathOutOfBounds {
			t.Errorf("expected PATH_OUT_OF_BOUNDS for %q, got %v", raw, err)
		}
	}
}

func TestCheckCaseMismatch(t *testing.T) {
	dir := t.TempDir()
	specDir := filepath.Join(dir, "specs")
	if err := os.MkdirAll(specDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(specDir, "Auth.md"), []byte("# auth\n"), 0644); err != nil {
		t.Fatal(err)
	}

	actual, mismatch, exists, err := CheckCaseMismatch(dir, "specs/Auth.md")
	if err != nil || !exists || mismatch || actual != "specs/Auth.md" {
		t.Fatalf("exact match failed: actual=%q mismatch=%v exists=%v err=%v", actual, mismatch, exists, err)
	}

	actual, mismatch, exists, err = CheckCaseMismatch(dir, "specs/auth.md")
	if err != nil || !exists || !mismatch || actual != "specs/Auth.md" {
		t.Fatalf("expected case mismatch to specs/Auth.md: actual=%q mismatch=%v exists=%v err=%v", actual, mismatch, exists, err)
	}
}

func TestNormalizeSpecRootPattern(t *testing.T) {
	valid := map[string]string{
		"specs/*.md":       "specs/*.md",
		`specs\**\*.md`:    "specs/**/*.md",
		"specs/":           "specs/",
		"specs/01-auth.md": "specs/01-auth.md",
		".":                ".",
		"./":               ".",
	}
	for raw, want := range valid {
		got, err := NormalizeSpecRootPattern(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeSpecRootPattern(%q) = (%q, %v), want (%q, nil)", raw, got, err, want)
		}
	}

	invalid := []string{
		"../**/*.md",
		"specs/../../secret.md",
		"/etc/*.md",
		`C:\specs\*.md`,
	}
	for _, raw := range invalid {
		_, err := NormalizeSpecRootPattern(raw)
		ae, ok := errs.As(err)
		if !ok || ae.Code != errs.ErrPathOutOfBounds {
			t.Errorf("expected PATH_OUT_OF_BOUNDS for %q, got %v", raw, err)
		}
	}
}
