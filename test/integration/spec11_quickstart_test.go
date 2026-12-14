package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// TestSpec11QuickstartEndToEnd verifies the documented 5-minute Quickstart flow
// in docs/quickstart.md end-to-end inside an isolated t.TempDir() (zero bit-rot in CI).
func TestSpec11QuickstartEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "syspec-demo")
	initGitRepo(t, repo)

	// Step 1: initial commit
	writeFile(t, filepath.Join(repo, "main.go"), "package main\n\nfunc main() {}\n")
	runGit(t, repo, "add", "main.go")
	runGit(t, repo, "commit", "-m", "chore: initial commit")

	// Step 2: init embedded with glob auto-discovery
	code, resp, _ := runSyspec(t, repo, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--specs", "specs/**/*.md", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("quickstart step 2 init failed: code=%d resp=%+v", code, resp)
	}

	// Step 3: add first spec in embedded repo
	specsDir := filepath.Join(repo, ".specs")
	writeFile(t, filepath.Join(specsDir, "specs/greeting.md"), "# Greeting Specification\n\nGreet the caller with \"Hello, World!\".\n")
	runGit(t, specsDir, "add", "specs/greeting.md")
	runGit(t, specsDir, "commit", "-m", "docs: add greeting spec")

	// Step 4: drift --fail-on-drift --fail-on-unknown -> exit 2 (UNKNOWN)
	code, resp, _ = runSyspec(t, repo, "drift", "--fail-on-drift", "--fail-on-unknown", "--json")
	if code != errs.ExitDrift || findSpec(t, resp, "specs/greeting.md")["status"] != errs.StatusUnknown {
		t.Fatalf("quickstart step 4 expected exit 2 UNKNOWN, got code=%d resp=%+v", code, resp)
	}

	// Optional start -> BUILDING
	code, resp, _ = runSyspec(t, repo, "start", "--spec", "specs/greeting.md", "--note", "Implementing greeting", "--stage", "--json")
	if code != 0 || !resp.OK || resp.Data["status"] != errs.StatusBuilding {
		t.Fatalf("quickstart step 4 start failed: code=%d resp=%+v", code, resp)
	}

	// Step 5: implement code, commit code first, mark aligned, commit .syspec.json separately
	writeFile(t, filepath.Join(repo, "main.go"), "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"Hello, World!\") }\n")
	runGit(t, repo, "add", "main.go")
	runGit(t, repo, "commit", "-m", "feat: implement greeting spec")
	code, resp, _ = runSyspec(t, repo, "mark", "--spec", "specs/greeting.md", "--commit", "HEAD", "--files-mode", "merge", "--stage", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("quickstart step 5 mark failed: code=%d resp=%+v", code, resp)
	}
	runGit(t, repo, "commit", "-m", "chore(syspec): mark greeting spec aligned")

	// Step 6: verify zero drift (exit 0, ALIGNED)
	code, resp, _ = runSyspec(t, repo, "drift", "--fail-on-drift", "--json")
	if code != 0 || findSpec(t, resp, "specs/greeting.md")["status"] != errs.StatusAligned {
		t.Fatalf("quickstart step 6 expected exit 0 ALIGNED, got code=%d resp=%+v", code, resp)
	}

	// Step 7: modify spec -> SPEC_DRIFT (exit 2), diff, update code, re-mark -> ALIGNED (exit 0)
	writeFile(t, filepath.Join(specsDir, "specs/greeting.md"), "# Greeting Specification\n\nGreet the caller with \"Hello, git-syspec!\".\n")
	runGit(t, specsDir, "add", "specs/greeting.md")
	runGit(t, specsDir, "commit", "-m", "docs: update greeting message")

	code, resp, _ = runSyspec(t, repo, "drift", "--fail-on-drift", "--json")
	if code != errs.ExitDrift || findSpec(t, resp, "specs/greeting.md")["status"] != errs.StatusSpecDrift {
		t.Fatalf("quickstart step 7 expected exit 2 SPEC_DRIFT, got code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, repo, "diff", "--spec", "specs/greeting.md", "--json")
	if code != 0 || !resp.OK || resp.Data["hasChanges"] != true {
		t.Fatalf("quickstart step 7 diff failed: code=%d resp=%+v", code, resp)
	}

	writeFile(t, filepath.Join(repo, "main.go"), "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"Hello, git-syspec!\") }\n")
	runGit(t, repo, "add", "main.go")
	runGit(t, repo, "commit", "-m", "feat: update greeting message")
	code, resp, _ = runSyspec(t, repo, "mark", "--spec", "specs/greeting.md", "--commit", "HEAD", "--files-mode", "merge", "--stage", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("quickstart step 7 re-mark failed: code=%d resp=%+v", code, resp)
	}
	runGit(t, repo, "commit", "-m", "chore(syspec): realign greeting spec")

	code, resp, _ = runSyspec(t, repo, "drift", "--fail-on-drift", "--json")
	if code != 0 || findSpec(t, resp, "specs/greeting.md")["status"] != errs.StatusAligned {
		t.Fatalf("quickstart step 7 final drift expected exit 0 ALIGNED, got code=%d resp=%+v", code, resp)
	}

	// Verify required Community Health Pack files exist in repository root/.github
	root := filepath.Join("..", "..")
	requiredFiles := []string{
		"docs/quickstart.md",
		"CONTRIBUTING.md",
		"CODE_OF_CONDUCT.md",
		"SECURITY.md",
		"CHANGELOG.md",
		".github/ISSUE_TEMPLATE/bug_report.yml",
		".github/ISSUE_TEMPLATE/feature_request.yml",
		".github/ISSUE_TEMPLATE/config.yml",
		".github/PULL_REQUEST_TEMPLATE.md",
		".github/dependabot.yml",
	}
	for _, rel := range requiredFiles {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing required Community Health file %s: %v", rel, err)
		}
	}
}
