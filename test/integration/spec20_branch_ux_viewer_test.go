package integration

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/cli"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestSpec20BranchTrackingUXAndViewerCLI(t *testing.T) {
	tmp := t.TempDir()

	// Create remote bare specs repo with unambiguous & ambiguous short names + directory spec
	specsWork := filepath.Join(tmp, "specs-work")
	specsBare := filepath.Join(tmp, "specs-remote.git")
	initGitRepo(t, specsWork)
	writeFile(t, filepath.Join(specsWork, "specs/auth/oauth2.md"), "# OAuth2 v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/v1/billing.md"), "# Billing v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/v2/billing.md"), "# Billing v2\n")
	writeFile(t, filepath.Join(specsWork, "specs/bundle/a.md"), "# Bundle A\n")
	writeFile(t, filepath.Join(specsWork, "specs/bundle/b.md"), "# Bundle B\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "initial specs")
	runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)

	// Create code repo on main
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\nfunc main(){}\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "initial code")

	// 1. Fresh init without --base-branch auto-detects baseBranch = "main"
	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/**/*.md,specs/bundle/", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init failed: code=%d resp=%+v", code, resp)
	}
	cfg, err := config.Load(codeDir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseBranch != "main" {
		t.Fatalf("expected auto-detected baseBranch 'main', got %q", cfg.BaseBranch)
	}
	runGit(t, codeDir, "add", ".syspec.json", "AGENTS.md")
	runGit(t, codeDir, "commit", "-m", "chore: init syspec")

	// 2. Ambiguous short name "billing" MUST fail closed with AMBIGUOUS_SPEC
	code, resp, _ = runSyspec(t, codeDir, "show", "billing", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrAmbiguousSpec {
		t.Fatalf("expected AMBIGUOUS_SPEC for 'billing', got code=%d resp=%+v", code, resp)
	}

	// Disambiguated suffix "v2/billing.md" resolves cleanly via positional arg
	code, resp, _ = runSyspec(t, codeDir, "show", "v2/billing.md", "--json")
	if code != 0 || !resp.OK || resp.Data["specPath"] != "specs/v2/billing.md" {
		t.Fatalf("expected v2/billing.md to resolve, got code=%d resp=%+v", code, resp)
	}

	// Unique stem "oauth2" resolves cleanly via positional arg
	code, resp, _ = runSyspec(t, codeDir, "show", "oauth2", "--json")
	if code != 0 || !resp.OK || resp.Data["specPath"] != "specs/auth/oauth2.md" {
		t.Fatalf("expected oauth2 to resolve, got code=%d resp=%+v", code, resp)
	}

	// Directory spec --file reads subfile zero-checkout and blocks traversal
	code, resp, _ = runSyspec(t, codeDir, "show", "bundle", "--file", "b.md", "--json")
	if code != 0 || !resp.OK || resp.Data["file"] != "b.md" || !strings.Contains(resp.Data["content"].(string), "# Bundle B") {
		t.Fatalf("expected show bundle --file b.md to succeed, got code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "show", "bundle", "--file", "../auth/oauth2.md", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS for traversal --file, got code=%d resp=%+v", code, resp)
	}

	// 3. Switch to feature branch feat/auth, start via positional short name + --commit-config
	runGit(t, codeDir, "checkout", "-b", "feat/auth")
	code, resp, _ = runSyspec(t, codeDir, "start", "oauth2", "--commit-config", "--json")
	if code != 0 || !resp.OK || resp.Data["committed"] != true || resp.Data["configDirty"] != false {
		t.Fatalf("start --commit-config failed: code=%d resp=%+v", code, resp)
	}
	// Also claim v2/billing.md on feat/auth so we can test --all-building later
	code, resp, _ = runSyspec(t, codeDir, "start", "v2/billing.md", "--commit-config", "--json")
	if code != 0 || !resp.OK || resp.Data["committed"] != true {
		t.Fatalf("second start --commit-config failed: code=%d resp=%+v", code, resp)
	}

	// Implement code commit on feat/auth
	writeFile(t, filepath.Join(codeDir, "oauth2.go"), "package main\n")
	writeFile(t, filepath.Join(codeDir, "billing_v2.go"), "package main\n")
	runGit(t, codeDir, "add", "oauth2.go", "billing_v2.go")
	runGit(t, codeDir, "commit", "-m", "feat: implement oauth2 and billing v2")
	implSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	// 4. Mark all BUILDING specs on current branch in one shot (default commit=HEAD, auto branch=feat/auth, --commit-config)
	code, resp, _ = runSyspec(t, codeDir, "mark", "--all-building", "--files-mode", "merge", "--commit-config", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("mark --all-building failed: code=%d resp=%+v", code, resp)
	}
	if resp.Data["count"] != float64(2) || resp.Data["branch"] != "feat/auth" || resp.Data["commitSha"] != implSHA || resp.Data["committed"] != true {
		t.Fatalf("unexpected batch mark result: %+v", resp.Data)
	}

	// Drift JSON must report branch=feat/auth and UNMERGED_COMMIT (relative to auto-detected baseBranch=main)
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift failed: code=%d resp=%+v", code, resp)
	}
	oauthItem := findSpec(t, resp, "specs/auth/oauth2.md")
	if oauthItem["status"] != errs.StatusAligned || oauthItem["branch"] != "feat/auth" {
		t.Fatalf("expected specs/auth/oauth2.md ALIGNED on feat/auth, got %+v", oauthItem)
	}
	if !hasSignal(oauthItem, errs.StatusUnmergedCommit) {
		t.Fatalf("expected UNMERGED_COMMIT signal on feat/auth, got %+v", oauthItem)
	}

	// Markdown format must display branch feat/auth
	var mdOut, mdErr bytes.Buffer
	mdCode := cli.NewApp(&mdOut, &mdErr, codeDir).Run(context.Background(), []string{"drift", "--format", "markdown"})
	if mdCode != 0 || !strings.Contains(mdOut.String(), "branch feat/auth") {
		t.Fatalf("expected markdown drift output to include 'branch feat/auth', got code=%d:\n%s", mdCode, mdOut.String())
	}

	// 5. Re-mark oauth2 from another branch -> previous branch must be preserved in history[]
	runGit(t, codeDir, "checkout", "-b", "fix/oauth2-pkce")
	writeFile(t, filepath.Join(codeDir, "oauth2.go"), "package main\n// pkce fix\n")
	runGit(t, codeDir, "add", "oauth2.go")
	runGit(t, codeDir, "commit", "-m", "fix(auth): harden pkce")
	code, resp, _ = runSyspec(t, codeDir, "mark", "oauth2", "--commit-config", "--json")
	if code != 0 || !resp.OK || resp.Data["branch"] != "fix/oauth2-pkce" {
		t.Fatalf("re-mark on fix/oauth2-pkce failed: code=%d resp=%+v", code, resp)
	}
	cfgAfter, err := config.Load(codeDir)
	if err != nil {
		t.Fatal(err)
	}
	m := cfgAfter.FindMappingByPath("specs/auth/oauth2.md")
	if m == nil || m.Branch != "fix/oauth2-pkce" || len(m.History) != 1 || m.History[0].Branch != "feat/auth" {
		t.Fatalf("expected history to preserve prior branch 'feat/auth', got %+v", m)
	}

	// 6. Verify view help and completion include view subcommand
	code, resp, _ = runSyspec(t, codeDir, "view", "--help", "--json")
	if code != 0 || !resp.OK || resp.Data["command"] != "view" {
		t.Fatalf("view --help --json failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "completion", "bash", "--json")
	if code != 0 || !resp.OK || !strings.Contains(resp.Data["script"].(string), "view)") {
		t.Fatalf("completion bash missing view subcommand: code=%d resp=%+v", code, resp)
	}

	// Ensure working tree is clean after --commit-config operations
	if st := runGit(t, codeDir, "status", "--porcelain"); st != "" {
		t.Fatalf("expected clean working tree after --commit-config, got:\n%s", st)
	}
}
