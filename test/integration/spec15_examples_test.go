package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// TestSpec15ExamplesCatalog verifies all 4 progressive scenarios from examples/
// cross-platform (Windows, Linux, macOS) inside isolated t.TempDir() directories.
func TestSpec15ExamplesCatalog(t *testing.T) {
	// Verify all documented example files exist
	root := filepath.Join("..", "..")
	expectedFiles := []string{
		"examples/README.md",
		"examples/01-embedded-quickstart/README.md",
		"examples/01-embedded-quickstart/run.sh",
		"examples/02-remote-1-to-n/README.md",
		"examples/02-remote-1-to-n/run.sh",
		"examples/03-monorepo-scoped/README.md",
		"examples/03-monorepo-scoped/run.sh",
		"examples/04-api-refactoring-propose/README.md",
		"examples/04-api-refactoring-propose/run.sh",
	}
	for _, rel := range expectedFiles {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing example artifact %s: %v", rel, err)
		}
	}

	t.Run("02-remote-1-to-n", func(t *testing.T) {
		tmp := t.TempDir()
		specsWork := filepath.Join(tmp, "specs-work")
		specsBare := filepath.Join(tmp, "specs-remote.git")
		initGitRepo(t, specsWork)
		writeFile(t, filepath.Join(specsWork, "specs/orders-api.md"), "# Orders API v1\n")
		runGit(t, specsWork, "add", ".")
		runGit(t, specsWork, "commit", "-m", "orders v1")
		runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
		runGit(t, specsWork, "remote", "add", "origin", specsBare)

		apiRepo := filepath.Join(tmp, "service-api")
		webRepo := filepath.Join(tmp, "client-web")
		for _, pair := range [][2]string{{apiRepo, "server.go"}, {webRepo, "client.ts"}} {
			initGitRepo(t, pair[0])
			writeFile(t, filepath.Join(pair[0], pair[1]), "// v1\n")
			runGit(t, pair[0], "add", pair[1])
			runGit(t, pair[0], "commit", "-m", "v1")
			c, r, _ := runSyspec(t, pair[0], "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/**/*.md", "--json")
			if c != 0 || !r.OK {
				t.Fatalf("init %s failed: %+v", pair[0], r)
			}
			c, r, _ = runSyspec(t, pair[0], "mark", "--spec", "specs/orders-api.md", "--commit", "HEAD", "--stage", "--json")
			if c != 0 || !r.OK {
				t.Fatalf("mark %s failed: %+v", pair[0], r)
			}
			runGit(t, pair[0], "commit", "-m", "chore(syspec): mark v1")
		}

		// Update shared spec upstream
		writeFile(t, filepath.Join(specsWork, "specs/orders-api.md"), "# Orders API v2\nCursor pagination.\n")
		runGit(t, specsWork, "add", "specs/orders-api.md")
		runGit(t, specsWork, "commit", "-m", "orders v2")
		runGit(t, specsWork, "push", "origin", "main")

		// Both repos sync and independently see SPEC_DRIFT (exit 2)
		for _, rdir := range []string{apiRepo, webRepo} {
			c, r, _ := runSyspec(t, rdir, "sync", "--json")
			if c != 0 || !r.OK {
				t.Fatalf("sync %s failed: %+v", rdir, r)
			}
			c, _, _ = runSyspec(t, rdir, "drift", "--fail-on-drift", "--json")
			if c != errs.ExitDrift {
				t.Fatalf("expected exit 2 SPEC_DRIFT in %s, got %d", rdir, c)
			}
		}

		// Align service-api independently; client-web stays drifted
		writeFile(t, filepath.Join(apiRepo, "server.go"), "// v2\n")
		runGit(t, apiRepo, "add", "server.go")
		runGit(t, apiRepo, "commit", "-m", "feat: v2")
		_, _, _ = runSyspec(t, apiRepo, "mark", "--spec", "specs/orders-api.md", "--commit", "HEAD", "--files-mode", "merge", "--stage", "--json")
		runGit(t, apiRepo, "commit", "-m", "chore(syspec): align v2")

		if c, _, _ := runSyspec(t, apiRepo, "drift", "--fail-on-drift", "--json"); c != 0 {
			t.Fatalf("service-api expected exit 0, got %d", c)
		}
		if c, _, _ := runSyspec(t, webRepo, "drift", "--fail-on-drift", "--json"); c != errs.ExitDrift {
			t.Fatalf("client-web expected exit 2, got %d", c)
		}
	})

	t.Run("03-monorepo-scoped", func(t *testing.T) {
		tmp := t.TempDir()
		repo := filepath.Join(tmp, "mono")
		initGitRepo(t, repo)
		writeFile(t, filepath.Join(repo, "go.mod"), "module example.com/mono\n")
		writeFile(t, filepath.Join(repo, "services/billing/invoice.go"), "package billing\nvar V=1\n")
		writeFile(t, filepath.Join(repo, "services/auth/token.go"), "package auth\nvar V=1\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "scaffold")

		_, _, _ = runSyspec(t, repo, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--specs", "specs/**/*.md", "--shared-files", "go.mod,README.md", "--json")
		specsDir := filepath.Join(repo, ".specs")
		writeFile(t, filepath.Join(specsDir, "specs/billing.md"), "# Billing\n")
		writeFile(t, filepath.Join(specsDir, "specs/auth.md"), "# Auth\n")
		runGit(t, specsDir, "add", ".")
		runGit(t, specsDir, "commit", "-m", "add specs")

		_, _, _ = runSyspec(t, repo, "mark", "--spec", "specs/billing.md", "--commit", "HEAD", "--files", "services/billing/**", "--watch", "services/billing/**", "--stage", "--json")
		_, _, _ = runSyspec(t, repo, "mark", "--spec", "specs/auth.md", "--commit", "HEAD", "--files", "services/auth/**", "--watch", "services/auth/**", "--stage", "--json")
		runGit(t, repo, "commit", "-m", "chore(syspec): mark monorepo specs")

		// Touching go.mod must NOT trigger CODE_SHIFTED
		writeFile(t, filepath.Join(repo, "go.mod"), "module example.com/mono\n// v2\n")
		runGit(t, repo, "add", "go.mod")
		runGit(t, repo, "commit", "-m", "bump go.mod")
		if c, r, _ := runSyspec(t, repo, "drift", "--fail-on-drift", "--strict-heuristics", "--json"); c != 0 {
			t.Fatalf("shared file go.mod should not trigger CODE_SHIFTED: code=%d resp=%+v", c, r)
		}

		// Touching billing only triggers CODE_SHIFTED on billing (not auth)
		writeFile(t, filepath.Join(repo, "services/billing/invoice.go"), "package billing\nvar V=2\n")
		runGit(t, repo, "add", "services/billing/invoice.go")
		runGit(t, repo, "commit", "-m", "update billing")
		c, r, _ := runSyspec(t, repo, "drift", "--fail-on-drift", "--strict-heuristics", "--json")
		if c != errs.ExitDrift || !hasSignal(findSpec(t, r, "specs/billing.md"), errs.StatusCodeShifted) || hasSignal(findSpec(t, r, "specs/auth.md"), errs.StatusCodeShifted) {
			t.Fatalf("expected CODE_SHIFTED only on billing, got code=%d resp=%+v", c, r)
		}
	})

	t.Run("04-api-refactoring-propose", func(t *testing.T) {
		tmp := t.TempDir()
		specsWork := filepath.Join(tmp, "specs-work")
		specsBare := filepath.Join(tmp, "specs-remote.git")
		initGitRepo(t, specsWork)
		writeFile(t, filepath.Join(specsWork, "specs/search.md"), "# Search API\nLimit 20.\n")
		runGit(t, specsWork, "add", ".")
		runGit(t, specsWork, "commit", "-m", "search v1")
		runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
		runGit(t, specsWork, "remote", "add", "origin", specsBare)

		repo := filepath.Join(tmp, "code")
		initGitRepo(t, repo)
		writeFile(t, filepath.Join(repo, "search.go"), "package search\nconst Limit=20\n")
		runGit(t, repo, "add", "search.go")
		runGit(t, repo, "commit", "-m", "search v1")

		_, _, _ = runSyspec(t, repo, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/**/*.md", "--json")
		_, _, _ = runSyspec(t, repo, "mark", "--spec", "specs/search.md", "--commit", "HEAD", "--stage", "--json")
		runGit(t, repo, "commit", "-m", "chore(syspec): mark search v1")

		// Propose update
		draft := filepath.Join(tmp, "search-v2.md")
		writeFile(t, draft, "# Search API\nLimit 100.\n")
		c, propResp, _ := runSyspec(t, repo, "propose", "--spec", "specs/search.md", "--content-file", draft, "--message", "clarify limit 100", "--push", "--json")
		if c != 0 || !propResp.OK || propResp.Data["pushed"] != true {
			t.Fatalf("propose failed: code=%d resp=%+v", c, propResp)
		}
		branch, _ := propResp.Data["branch"].(string)

		// openProposals visible in drift --json
		_, driftBefore, _ := runSyspec(t, repo, "drift", "--json")
		if len(driftBefore.Data["openProposals"].([]any)) != 1 {
			t.Fatalf("expected 1 openProposal before merge, got %+v", driftBefore.Data["openProposals"])
		}

		// Merge upstream, sync --prune, realign
		runGit(t, specsWork, "fetch", "origin")
		runGit(t, specsWork, "merge", "--no-edit", "origin/"+branch)
		runGit(t, specsWork, "push", "origin", "main")

		c, syncResp, _ := runSyspec(t, repo, "sync", "--prune", "--json")
		if c != 0 || !syncResp.OK {
			t.Fatalf("sync --prune failed: %+v", syncResp)
		}
		_, driftAfter, _ := runSyspec(t, repo, "drift", "--json")
		if len(driftAfter.Data["openProposals"].([]any)) != 0 {
			t.Fatalf("expected 0 openProposals after sync --prune, got %+v", driftAfter.Data["openProposals"])
		}
	})
}
