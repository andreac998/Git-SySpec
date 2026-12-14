package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestSpec19GlobAutoDiscoveryAndLifecycle(t *testing.T) {
	tmp := t.TempDir()

	// Create remote bare specs repo with README.md at root + specs/ files + nested dir
	specsWork := filepath.Join(tmp, "specs-work")
	specsBare := filepath.Join(tmp, "specs-remote.git")
	initGitRepo(t, specsWork)
	writeFile(t, filepath.Join(specsWork, "README.md"), "# Specs Root Readme\n")
	writeFile(t, filepath.Join(specsWork, "specs/01-auth.md"), "# Auth v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/02-billing.md"), "# Billing v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/bundle/a.md"), "A\n")
	writeFile(t, filepath.Join(specsWork, "specs/bundle/b.md"), "B\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "initial specs")
	runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)

	// Create code repo
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\nfunc main(){}\n")
	runGit(t, codeDir, "add", "main.go")
	runGit(t, codeDir, "commit", "-m", "initial code")

	// Start with explicit file specRoot, mark 01-auth.md, then migrate to glob specs/*.md -> zero FILTER_CHANGED!
	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/01-auth.md", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init explicit failed: code=%d resp=%+v", code, resp)
	}
	authSHA := runGit(t, codeDir, "rev-parse", "HEAD")
	code, resp, _ = runSyspec(t, codeDir, "mark", "--spec", "specs/01-auth.md", "--commit", authSHA, "--stage", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("mark auth failed: %+v", resp)
	}
	runGit(t, codeDir, "commit", "-m", "chore(syspec): mark auth")

	// Reject traversal glob in --specs
	code, resp, _ = runSyspec(t, codeDir, "init", "--specs", "../**/*.md", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS for traversal glob, got code=%d resp=%+v", code, resp)
	}

	// Migrate to glob + explicit directory unit (coexistence + zero FILTER_CHANGED)
	code, resp, _ = runSyspec(t, codeDir, "init", "--specs", "specs/*.md,specs/01-auth.md,specs/bundle/", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init glob migration failed: code=%d resp=%+v", code, resp)
	}

	// Drift must show 01-auth ALIGNED (no FILTER_CHANGED!), 02-billing UNKNOWN, specs/bundle/ UNKNOWN, and NO README.md
	code, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("expected non-blocking exit 0 with UNKNOWN specs, got code=%d resp=%+v", code, resp)
	}
	if findSpec(t, resp, "specs/01-auth.md")["status"] != errs.StatusAligned {
		t.Fatalf("expected 01-auth ALIGNED after glob migration, got %+v", findSpec(t, resp, "specs/01-auth.md"))
	}
	if findSpec(t, resp, "specs/02-billing.md")["status"] != errs.StatusUnknown {
		t.Fatalf("expected 02-billing UNKNOWN, got %+v", findSpec(t, resp, "specs/02-billing.md"))
	}
	if findSpec(t, resp, "specs/bundle/")["status"] != errs.StatusUnknown {
		t.Fatalf("expected specs/bundle/ UNKNOWN, got %+v", findSpec(t, resp, "specs/bundle/"))
	}
	if hasSpecPath(resp.Data, "README.md") {
		t.Fatalf("README.md should not be indexed by specs/*.md")
	}

	// Filter --status UNKNOWN returns only UNKNOWN items while keeping global hasBlockingDrift intact
	code, resp, _ = runSyspec(t, codeDir, "drift", "--status", "UNKNOWN", "--fail-on-drift", "--fail-on-unknown", "--json")
	if code != errs.ExitDrift {
		t.Fatalf("expected exit 2 with --fail-on-unknown, got %d resp=%+v", code, resp)
	}
	specsList := resp.Data["specs"].([]any)
	if len(specsList) != 2 {
		t.Fatalf("expected 2 UNKNOWN specs in filtered output, got %d: %+v", len(specsList), specsList)
	}

	// Invalid --status returns INVALID_ARGUMENT JSON error
	code, resp, _ = runSyspec(t, codeDir, "drift", "--status", "BOGUS", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for bogus --status, got code=%d resp=%+v", code, resp)
	}

	// Start BUILDING on 02-billing as Alice
	code, resp, _ = runSyspec(t, codeDir, "start", "--spec", "specs/02-billing.md", "--assignee", "Alice", "--note", "WIP billing", "--stage", "--json")
	if code != 0 || !resp.OK || resp.Data["status"] != errs.StatusBuilding || resp.Data["action"] != "started" {
		t.Fatalf("start billing failed: code=%d resp=%+v", code, resp)
	}
	// Drift reports BUILDING with assignee & note
	code, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if code != 0 {
		t.Fatalf("BUILDING should not block --fail-on-drift, got %d", code)
	}
	bItem := findSpec(t, resp, "specs/02-billing.md")
	if bItem["status"] != errs.StatusBuilding {
		t.Fatalf("expected BUILDING status, got %+v", bItem)
	}
	bMeta, _ := bItem["building"].(map[string]any)
	if bMeta == nil || bMeta["assignee"] != "Alice" || bMeta["note"] != "WIP billing" {
		t.Fatalf("expected Alice building metadata, got %+v", bMeta)
	}

	// Conflict when Bob tries to start without --force
	code, resp, _ = runSyspec(t, codeDir, "start", "--spec", "specs/02-billing.md", "--assignee", "Bob", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrSpecAlreadyBuilding {
		t.Fatalf("expected SPEC_ALREADY_BUILDING, got code=%d resp=%+v", code, resp)
	}
	// Reassign with --force succeeds
	code, resp, _ = runSyspec(t, codeDir, "start", "--spec", "specs/02-billing.md", "--assignee", "Bob", "--force", "--json")
	if code != 0 || !resp.OK || resp.Data["action"] != "updated" {
		t.Fatalf("force reassign failed: code=%d resp=%+v", code, resp)
	}

	// Upstream changes 02-billing.md while BUILDING -> drift keeps BUILDING + emits SPEC_DRIFT signal!
	writeFile(t, filepath.Join(specsWork, "specs/02-billing.md"), "# Billing v2 (updated while building)\n")
	writeFile(t, filepath.Join(specsWork, "specs/03-payments.md"), "# Payments v1 (auto-discovered)\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "update billing and add payments")
	runGit(t, specsWork, "push", "origin", "main")

	code, resp, _ = runSyspec(t, codeDir, "sync", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("sync failed: %+v", resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 {
		t.Fatalf("drift failed: %+v", resp)
	}
	// Newly added 03-payments.md auto-discovered as UNKNOWN without touching specRoots!
	if findSpec(t, resp, "specs/03-payments.md")["status"] != errs.StatusUnknown {
		t.Fatalf("expected auto-discovered 03-payments.md UNKNOWN, got %+v", findSpec(t, resp, "specs/03-payments.md"))
	}
	bItem = findSpec(t, resp, "specs/02-billing.md")
	if bItem["status"] != errs.StatusBuilding || !hasSignal(bItem, errs.StatusSpecDrift) {
		t.Fatalf("expected BUILDING + SPEC_DRIFT signal when spec changed mid-build, got %+v", bItem)
	}

	// Cancel BUILDING on never-implemented spec -> returns to UNKNOWN
	code, resp, _ = runSyspec(t, codeDir, "start", "--spec", "specs/02-billing.md", "--cancel", "--json")
	if code != 0 || !resp.OK || resp.Data["action"] != "cancelled" || resp.Data["status"] != errs.StatusUnknown {
		t.Fatalf("cancel failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if findSpec(t, resp, "specs/02-billing.md")["status"] != errs.StatusUnknown {
		t.Fatalf("expected 02-billing back to UNKNOWN after cancel, got %+v", findSpec(t, resp, "specs/02-billing.md"))
	}

	// Start again then complete with `mark` -> transitions cleanly to ALIGNED and clears building
	code, resp, _ = runSyspec(t, codeDir, "start", "--spec", "specs/02-billing.md", "--assignee", "Bob", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("restart failed: %+v", resp)
	}
	writeFile(t, filepath.Join(codeDir, "billing.go"), "package main\nfunc Bill(){}\n")
	runGit(t, codeDir, "add", "billing.go")
	runGit(t, codeDir, "commit", "-m", "implement billing")
	code, resp, _ = runSyspec(t, codeDir, "mark", "--spec", "specs/02-billing.md", "--commit", "HEAD", "--stage", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("mark billing failed: %+v", resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	bItem = findSpec(t, resp, "specs/02-billing.md")
	if bItem["status"] != errs.StatusAligned || bItem["building"] != nil {
		t.Fatalf("expected ALIGNED with cleared building after mark, got %+v", bItem)
	}

	// Embedded mode glob auto-discovery smoke test
	embCode := filepath.Join(tmp, "emb-code")
	initGitRepo(t, embCode)
	writeFile(t, filepath.Join(embCode, "app.go"), "package main\n")
	runGit(t, embCode, "add", "app.go")
	runGit(t, embCode, "commit", "-m", "init app")
	code, resp, _ = runSyspec(t, embCode, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--specs", "specs/**/*.md", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("embedded init with glob failed: %+v", resp)
	}
	embSpecs := filepath.Join(embCode, ".specs")
	_ = os.MkdirAll(filepath.Join(embSpecs, "specs/sub"), 0755)
	writeFile(t, filepath.Join(embSpecs, "README.md"), "# Ignored\n")
	writeFile(t, filepath.Join(embSpecs, "specs/sub/feature.md"), "# Feature\n")
	runGit(t, embSpecs, "add", ".")
	runGit(t, embSpecs, "commit", "-m", "add feature spec")

	code, resp, _ = runSyspec(t, embCode, "drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("embedded drift failed: %+v", resp)
	}
	if findSpec(t, resp, "specs/sub/feature.md")["status"] != errs.StatusUnknown {
		t.Fatalf("expected embedded specs/sub/feature.md UNKNOWN, got %+v", resp.Data["specs"])
	}
	if hasSpecPath(resp.Data, "README.md") {
		t.Fatalf("embedded README.md should not be indexed by specs/**/*.md")
	}
}

func hasSpecPath(data map[string]any, path string) bool {
	specsAny, _ := data["specs"].([]any)
	for _, raw := range specsAny {
		if m, ok := raw.(map[string]any); ok && m["specPath"] == path {
			return true
		}
	}
	return false
}
