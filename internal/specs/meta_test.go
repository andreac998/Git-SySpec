package specs

import (
	"reflect"
	"testing"
)

func TestCanonicalRepoURLAndFrontmatterExtraction(t *testing.T) {
	// Equivalence across HTTPS, .git suffix, trailing slash, SSH, and SCP syntax
	variants := []string{
		"https://github.com/andreac998/git-syspec-vscode",
		"https://github.com/andreac998/git-syspec-vscode.git",
		"https://GITHUB.COM/andreac998/git-syspec-vscode/",
		"git@github.com:andreac998/git-syspec-vscode.git",
		"ssh://git@github.com/andreac998/git-syspec-vscode.git",
	}
	want := "https://github.com/andreac998/git-syspec-vscode"
	for _, raw := range variants {
		got, ok := CanonicalRepoURL(raw)
		if !ok || got != want {
			t.Fatalf("CanonicalRepoURL(%q) = (%q, %v), want (%q, true)", raw, got, ok, want)
		}
	}

	// Reject bare names, local paths, and embedded credentials
	invalid := []string{
		"Git-SySpec",
		"andreac998/git-syspec-vscode",
		"../local/repo",
		"https://user:secret@github.com/andreac998/git-syspec-vscode.git",
	}
	for _, raw := range invalid {
		if got, ok := CanonicalRepoURL(raw); ok {
			t.Fatalf("CanonicalRepoURL(%q) unexpectedly succeeded with %q", raw, got)
		}
	}

	// Frontmatter list + deduplication across SSH/HTTPS
	head := "---\ntitle: VS Code Extension\nrepos:\n  - https://github.com/andreac998/git-syspec-vscode.git\n  - git@github.com:andreac998/git-syspec-vscode.git\n  - https://github.com/andreac998/Git-SySpec\n  - not-a-url\n---\n# Spec 18\n"
	got := ExtractTargetRepos(head)
	wantList := []string{
		"https://github.com/andreac998/Git-SySpec",
		"https://github.com/andreac998/git-syspec-vscode",
	}
	if !reflect.DeepEqual(got, wantList) {
		t.Fatalf("ExtractTargetRepos() = %#v, want %#v", got, wantList)
	}

	// Inline single repo property
	single := "---\nrepo: https://github.com/andreac998/git-syspec-vscode/\n---\n# Spec 18\n"
	if got := ExtractTargetRepos(single); !reflect.DeepEqual(got, []string{"https://github.com/andreac998/git-syspec-vscode"}) {
		t.Fatalf("ExtractTargetRepos(single) = %#v", got)
	}

	// Markdown without frontmatter MUST NOT be scraped heuristically
	prose := "# Specifica 18 (`andreac998/vscode-git-syspec`)\n- **Repository satellite:** `andreac998/vscode-git-syspec`\n"
	if got := ExtractTargetRepos(prose); len(got) != 0 {
		t.Fatalf("expected nil for prose without frontmatter, got %#v", got)
	}
}
