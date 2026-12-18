package viewer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func runGitHelper(t *testing.T, r *gitx.Runner, dir string, args ...string) string {
	t.Helper()
	res, err := r.Run(context.Background(), gitx.RunOptions{Dir: dir}, args...)
	if err != nil {
		t.Fatalf("git %v failed in %s: %v\nstderr: %s", args, dir, err, res.StderrStr())
	}
	return strings.TrimSpace(res.StdoutStr())
}

func initTestRepo(t *testing.T, r *gitx.Runner, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runGitHelper(t, r, dir, "init")
	runGitHelper(t, r, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	runGitHelper(t, r, dir, "config", "user.name", "Test User")
	runGitHelper(t, r, dir, "config", "user.email", "test@example.com")
	runGitHelper(t, r, dir, "config", "commit.gpgsign", "false")
}

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestViewerRepoAndStandaloneModes(t *testing.T) {
	ctx := context.Background()
	r := gitx.NewRunner()
	tmp := t.TempDir()

	// Build remote bare specs repo with single file + directory spec
	specsWork := filepath.Join(tmp, "specs-work")
	specsBare := filepath.Join(tmp, "specs-remote.git")
	initTestRepo(t, r, specsWork)
	writeTestFile(t, filepath.Join(specsWork, "README.md"), "# Specs Repo Readme\n")
	writeTestFile(t, filepath.Join(specsWork, "LICENSE"), "MIT\n")
	writeTestFile(t, filepath.Join(specsWork, "notes/tip.md"), "# Agent Tip\n")
	writeTestFile(t, filepath.Join(specsWork, "specs/auth.md"), "---\nrepos:\n  - https://github.com/org/code.git\n  - https://github.com/andreac998/git-syspec-vscode\n---\n# Auth Spec\n\nUse PKCE.\n")
	writeTestFile(t, filepath.Join(specsWork, "specs/bundle/part1.md"), "# Part 1\n")
	writeTestFile(t, filepath.Join(specsWork, "specs/bundle/part2.md"), "# Part 2\n")
	runGitHelper(t, r, specsWork, "add", ".")
	runGitHelper(t, r, specsWork, "commit", "-m", "initial specs")
	runGitHelper(t, r, tmp, "clone", "--bare", specsWork, specsBare)

	// Build code repo on branch feat/auth with canonical origin URL
	codeDir := filepath.Join(tmp, "code")
	initTestRepo(t, r, codeDir)
	runGitHelper(t, r, codeDir, "remote", "add", "origin", "git@github.com:org/code.git")
	writeTestFile(t, filepath.Join(codeDir, "auth.go"), "package main\n")
	runGitHelper(t, r, codeDir, "add", ".")
	runGitHelper(t, r, codeDir, "commit", "-m", "init code")
	runGitHelper(t, r, codeDir, "checkout", "-b", "feat/auth")
	writeTestFile(t, filepath.Join(codeDir, "pkce.go"), "package main\n")
	runGitHelper(t, r, codeDir, "add", ".")
	runGitHelper(t, r, codeDir, "commit", "-m", "feat: pkce")

	codeCtx, err := r.ResolveRepoContext(ctx, codeDir)
	if err != nil {
		t.Fatal(err)
	}
	_, resolvedCommit, _, err := specs.EnsureRemoteCache(ctx, r, codeCtx.GitCommonDir, specsBare, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		SchemaVersion: config.CurrentSchemaVersion,
		BaseBranch:    "main",
		Specs: config.SpecsConfig{
			Mode:           config.ModeRemote,
			URL:            specsBare,
			PinnedRef:      "main",
			ResolvedCommit: resolvedCommit,
			SpecRoots:      []string{"specs/*.md", "specs/bundle/"},
			Filters:        canon.DefaultFilterRules(),
		},
	}
	if err := config.Save(codeDir, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := drift.MarkSpec(ctx, r, codeCtx, drift.MarkOptions{Spec: "auth", Commit: "HEAD"}); err != nil {
		t.Fatalf("MarkSpec via short name failed: %v", err)
	}

	// 1. Test repo-mode viewer
	srv, err := New(ctx, Options{WorkDir: codeDir, InitialSpec: "auth", Runner: r})
	if err != nil {
		t.Fatalf("viewer.New repo mode failed: %v", err)
	}
	defer srv.Cleanup()
	h := srv.Handler()

	// GET / serves HTML with security headers
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "git-syspec") {
		t.Fatalf("GET / failed: status=%d", rec.Code)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing security headers: %+v", rec.Header())
	}

	// POST is strictly rejected (read-only)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/overview", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 Method Not Allowed, got %d", rec.Code)
	}

	// GET /api/overview returns collections + branch metadata + initialSpec
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/overview failed: %d %s", rec.Code, rec.Body.String())
	}
	var ov OverviewPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.Standalone || ov.InitialSpec != "specs/auth.md" || len(ov.Collections) != 1 || len(ov.Collections[0].Items) != 2 {
		t.Fatalf("unexpected overview payload: %+v", ov)
	}
	if ov.CodeRepoName != "code" || ov.CodeRepoURL != "https://github.com/org/code" || ov.SpecsRepoLabel != "specs-remote" {
		t.Fatalf("expected repo identity (code / https://github.com/org/code / specs-remote), got name=%q url=%q specs=%q", ov.CodeRepoName, ov.CodeRepoURL, ov.SpecsRepoLabel)
	}
	var authItem *ViewerItem
	for i := range ov.Collections[0].Items {
		if ov.Collections[0].Items[i].SpecPath == "specs/auth.md" {
			authItem = &ov.Collections[0].Items[i]
		}
	}
	if authItem == nil || authItem.Branch != "feat/auth" || authItem.Status != errs.StatusAligned {
		t.Fatalf("expected specs/auth.md ALIGNED on feat/auth, got %+v", authItem)
	}
	if len(authItem.TargetRepos) != 2 || authItem.TargetRepos[0] != "https://github.com/andreac998/git-syspec-vscode" || authItem.TargetRepos[1] != "https://github.com/org/code" {
		t.Fatalf("expected canonical targetRepos URLs, got %+v", authItem.TargetRepos)
	}

	// GET /api/spec reads file & directory subfile zero-checkout
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spec?path=specs/auth.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Use PKCE.") {
		t.Fatalf("GET /api/spec file failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spec?path=specs/bundle/&file=part2.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "# Part 2") {
		t.Fatalf("GET /api/spec dir file failed: %d %s", rec.Code, rec.Body.String())
	}

	// Traversal query is blocked
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spec?path=../secret.md", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for traversal path, got %d", rec.Code)
	}

	// 2. Test standalone --remote mode (no code repo required)
	standaloneSrv, err := New(ctx, Options{RemoteURL: specsBare, Ref: "main", Runner: r})
	if err != nil {
		t.Fatalf("viewer.New standalone failed: %v", err)
	}
	defer standaloneSrv.Cleanup()
	sh := standaloneSrv.Handler()

	rec = httptest.NewRecorder()
	sh.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("standalone overview failed: %d %s", rec.Code, rec.Body.String())
	}
	var sov OverviewPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &sov); err != nil {
		t.Fatal(err)
	}
	if !sov.Standalone || len(sov.Collections[0].Items) == 0 {
		t.Fatalf("expected standalone items, got %+v", sov)
	}
	for _, it := range sov.Collections[0].Items {
		if it.SpecPath == "README.md" || it.SpecPath == "LICENSE" {
			t.Fatalf("expected default root meta file %s to be excluded in standalone mode", it.SpecPath)
		}
	}

	// Standalone --dir specs scopes exclusively to specs/ (excluding notes/tip.md and README.md)
	dirSrv, err := New(ctx, Options{RemoteURL: specsBare, Ref: "main", Dirs: []string{"specs"}, Runner: r})
	if err != nil {
		t.Fatalf("viewer.New standalone --dir specs failed: %v", err)
	}
	defer dirSrv.Cleanup()
	rec = httptest.NewRecorder()
	dirSrv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	var dov OverviewPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &dov); err != nil {
		t.Fatal(err)
	}
	if len(dov.Collections[0].Items) != 3 {
		t.Fatalf("expected 3 files under --dir specs, got %+v", dov.Collections[0].Items)
	}
	for _, it := range dov.Collections[0].Items {
		if !strings.HasPrefix(it.SpecPath, "specs/") {
			t.Fatalf("unexpected item outside --dir specs: %s", it.SpecPath)
		}
	}

	// Traversal --dir is strictly blocked
	_, err = New(ctx, Options{RemoteURL: specsBare, Ref: "main", Dirs: []string{"../escape"}, Runner: r})
	aeDir, okDir := errs.As(err)
	if !okDir || aeDir.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS for traversal --dir, got %v", err)
	}

	// Credentials in standalone --remote URL are strictly blocked
	_, err = New(ctx, Options{RemoteURL: "https://user:secret@github.com/org/specs.git", Runner: r})
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrCredentialsInURL {
		t.Fatalf("expected CREDENTIALS_IN_URL_FORBIDDEN, got %v", err)
	}
}

func TestViewerFastAndFullOverviewRepoScopeParity(t *testing.T) {
	ctx := context.Background()
	r := gitx.NewRunner()
	tmp := t.TempDir()

	specsWork := filepath.Join(tmp, "hub-work")
	specsBare := filepath.Join(tmp, "hub.git")
	initTestRepo(t, r, specsWork)
	writeTestFile(t, filepath.Join(specsWork, "specs", "this-app.md"), "---\nrepo: https://github.com/acme/this-app\n---\n# This App\n")
	writeTestFile(t, filepath.Join(specsWork, "specs", "other-app.md"), "---\nrepo: https://github.com/acme/other-app\n---\n# Other App\n")
	writeTestFile(t, filepath.Join(specsWork, "specs", "shared.md"), "# Shared Spec\n")
	runGitHelper(t, r, specsWork, "add", ".")
	runGitHelper(t, r, specsWork, "commit", "-m", "add multi-repo specs")
	runGitHelper(t, r, tmp, "clone", "--bare", specsWork, specsBare)
	runGitHelper(t, r, specsBare, "symbolic-ref", "HEAD", "refs/heads/main")
	specsHead := runGitHelper(t, r, specsWork, "rev-parse", "HEAD")

	codeDir := filepath.Join(tmp, "this-app")
	initTestRepo(t, r, codeDir)
	runGitHelper(t, r, codeDir, "remote", "add", "origin", "https://github.com/acme/this-app.git")
	writeTestFile(t, filepath.Join(codeDir, "README.md"), "# this-app\n")
	cfg := &config.Config{
		SchemaVersion: config.CurrentSchemaVersion,
		RepoScope:     config.RepoScopeThisRepo,
		HistoryLimit:  config.DefaultHistoryLimit,
		Specs: config.SpecsConfig{
			Mode:           config.ModeRemote,
			URL:            specsBare,
			PinnedRef:      "main",
			ResolvedCommit: specsHead,
			SpecRoots:      []string{"specs/**/*"},
			Filters:        canon.DefaultFilterRules(),
		},
		Mappings: []config.Mapping{},
	}
	if err := config.Save(codeDir, cfg); err != nil {
		t.Fatal(err)
	}
	runGitHelper(t, r, codeDir, "add", ".")
	runGitHelper(t, r, codeDir, "commit", "-m", "init repo")

	srv, err := New(ctx, Options{WorkDir: codeDir, Runner: r})
	if err != nil {
		t.Fatalf("viewer.New failed: %v", err)
	}
	defer srv.Cleanup()

	fast, err := srv.loadFastOverview(ctx, false)
	if err != nil {
		t.Fatalf("loadFastOverview failed: %v", err)
	}
	full, err := srv.loadOverview(ctx, false)
	if err != nil {
		t.Fatalf("loadOverview failed: %v", err)
	}

	check := func(name string, ov *OverviewPayload) {
		t.Helper()
		if ov.RepoScope != config.RepoScopeThisRepo {
			t.Fatalf("%s: expected repoScope=this-repo, got %q", name, ov.RepoScope)
		}
		if ov.SkippedOtherRepos != 1 {
			t.Fatalf("%s: expected skippedOtherRepos=1, got %d", name, ov.SkippedOtherRepos)
		}
		items := ov.Collections[0].Items
		if len(items) != 2 {
			t.Fatalf("%s: expected 2 visible specs (this-app + shared), got %d: %+v", name, len(items), items)
		}
		for _, it := range items {
			if it.SpecPath == "specs/other-app.md" {
				t.Fatalf("%s: other-app.md should have been skipped under this-repo scope", name)
			}
		}
	}
	check("fast", fast)
	check("full", full)
}
