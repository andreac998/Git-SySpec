package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/cli"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

type jsonResp struct {
	SchemaVersion int            `json:"schemaVersion"`
	Command       string         `json:"command"`
	OK            bool           `json:"ok"`
	ExitCode      int            `json:"exitCode"`
	Warnings      []errs.Warning `json:"warnings"`
	Error         *errs.Error    `json:"error"`
	Data          map[string]any `json:"data"`
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init")
	runGit(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	runGit(t, dir, "config", "user.name", "Test User")
	runGit(t, dir, "config", "user.email", "test@example.com")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func runSyspec(t *testing.T, dir string, args ...string) (int, jsonResp, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	app := cli.NewApp(&stdout, &stderr, dir)
	code := app.Run(context.Background(), args)

	var resp jsonResp
	if cli.HasJSONFlag(args) {
		if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
			t.Fatalf("stdout was not strictly valid JSON for args %v:\nerr=%v\nstdout=%s\nstderr=%s",
				args, err, stdout.String(), stderr.String())
		}
	}
	return code, resp, stderr.String()
}

func hasWarning(warnings []errs.Warning, code string) bool {
	for _, w := range warnings {
		if w.Code == code {
			return true
		}
	}
	return false
}

func findSpec(t *testing.T, resp jsonResp, specPath string) map[string]any {
	t.Helper()
	specsList, _ := resp.Data["specs"].([]any)
	for _, raw := range specsList {
		m, _ := raw.(map[string]any)
		if m["specPath"] == specPath {
			return m
		}
	}
	t.Fatalf("spec %q not found in drift response: %+v", specPath, resp.Data)
	return nil
}

func hasSignal(spec map[string]any, sig string) bool {
	sigs, _ := spec["signals"].([]any)
	for _, s := range sigs {
		if s == sig {
			return true
		}
	}
	return false
}

func TestRemoteFullLifecycleAnd1ToNAndRefDiverged(t *testing.T) {
	tmp := t.TempDir()
	specsBare := filepath.Join(tmp, "specs.git")
	specsWork := filepath.Join(tmp, "specs-work")
	codeA := filepath.Join(tmp, "code-a")
	codeB := filepath.Join(tmp, "code-b")

	// Create bare specs-repo + seed commit + annotated tag v1.0.0
	if err := os.MkdirAll(specsBare, 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, specsBare, "init", "--bare")

	initGitRepo(t, specsWork)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "# Auth Spec v1\nLogin via token.\n")
	writeFile(t, filepath.Join(specsWork, "specs/billing/a.md"), "Billing A\n")
	writeFile(t, filepath.Join(specsWork, "specs/billing/b.md"), "Billing B\n")
	writeFile(t, filepath.Join(specsWork, "specs/lfs-asset.bin"),
		"version https://git-lfs.github.com/spec/v1\noid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\nsize 2048\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "initial specs")
	runGit(t, specsWork, "tag", "-a", "v1.0.0", "-m", "annotated release tag")
	runGit(t, specsWork, "push", "origin", "main", "--tags")

	// Init two code repos (1:N topology)
	for _, repo := range []string{codeA, codeB} {
		initGitRepo(t, repo)
		writeFile(t, filepath.Join(repo, "app.go"), "package main\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "init code")
	}

	// Init code-a pinned to annotated tag v1.0.0 (must dereference ^{commit})
	exitCode, resp, _ := runSyspec(t, codeA,
		"init", "--mode", "remote", "--remote", specsBare, "--ref", "v1.0.0",
		"--specs", "specs/auth.md,specs/billing/,specs/lfs-asset.bin",
		"--base-branch", "main", "--shared-files", "go.mod", "--json")
	if exitCode != 0 || !resp.OK {
		t.Fatalf("init failed: code=%d resp=%+v", exitCode, resp)
	}
	if !hasWarning(resp.Warnings, errs.WarnLFSPointerDetected) {
		t.Fatalf("expected LFS_POINTER_DETECTED warning, got %+v", resp.Warnings)
	}
	if resp.Data["pinnedRef"] != "v1.0.0" || resp.Data["resolvedCommit"] == "" {
		t.Fatalf("expected pinnedRef=v1.0.0 and resolvedCommit, got %+v", resp.Data)
	}

	// Unmarked specs -> UNKNOWN (non-blocking by default, exit 2 with --fail-on-unknown)
	exitCode, resp, _ = runSyspec(t, codeA, "drift", "--fail-on-drift", "--json")
	if exitCode != 0 {
		t.Fatalf("expected exit 0 for UNKNOWN specs without --fail-on-unknown, got %d resp=%+v", exitCode, resp)
	}
	if findSpec(t, resp, "specs/auth.md")["status"] != errs.StatusUnknown {
		t.Fatalf("expected specs/auth.md UNKNOWN, got %+v", findSpec(t, resp, "specs/auth.md"))
	}
	exitCode, resp, _ = runSyspec(t, codeA, "drift", "--fail-on-drift", "--fail-on-unknown", "--json")
	if exitCode != errs.ExitDrift {
		t.Fatalf("expected exit 2 for UNKNOWN specs with --fail-on-unknown, got %d resp=%+v", exitCode, resp)
	}

	// Implement auth & mark --stage
	writeFile(t, filepath.Join(codeA, "auth.go"), "package main\nfunc Auth(){}\n")
	runGit(t, codeA, "add", "auth.go")
	runGit(t, codeA, "commit", "-m", "implement auth")
	authCommit := runGit(t, codeA, "rev-parse", "HEAD")

	exitCode, resp, _ = runSyspec(t, codeA, "mark", "--spec", "specs/auth.md", "--commit", authCommit, "--stage", "--json")
	if exitCode != 0 || !resp.OK || resp.Data["staged"] != true || resp.Data["configDirty"] != true {
		t.Fatalf("mark auth failed: code=%d resp=%+v", exitCode, resp)
	}
	// Mark billing directory spec and LFS spec
	exitCode, _, _ = runSyspec(t, codeA, "mark", "--spec", "specs/billing/", "--commit", authCommit, "--stage", "--json")
	if exitCode != 0 {
		t.Fatalf("mark billing dir failed")
	}
	exitCode, _, _ = runSyspec(t, codeA, "mark", "--spec", "specs/lfs-asset.bin", "--commit", authCommit, "--stage", "--json")
	if exitCode != 0 {
		t.Fatalf("mark lfs spec failed")
	}
	runGit(t, codeA, "add", "AGENTS.md", ".syspec.json")
	runGit(t, codeA, "commit", "-m", "record syspec mappings")

	// Drift must now be ALIGNED with exit 0
	exitCode, resp, _ = runSyspec(t, codeA, "drift", "--fail-on-drift", "--json")
	if exitCode != 0 || !resp.OK {
		t.Fatalf("expected ALIGNED exit 0, got %d resp=%+v", exitCode, resp)
	}
	authSpec := findSpec(t, resp, "specs/auth.md")
	if authSpec["status"] != errs.StatusAligned {
		t.Fatalf("expected ALIGNED, got %+v", authSpec)
	}

	// Worktree test: add a linked worktree to codeA and verify shared bare cache works seamlessly
	wtDir := filepath.Join(tmp, "code-a-wt")
	runGit(t, codeA, "worktree", "add", "-b", "feature/wt", wtDir)
	exitCode, resp, _ = runSyspec(t, wtDir, "drift", "--fail-on-drift", "--json")
	if exitCode != 0 || !resp.OK {
		t.Fatalf("drift in linked worktree failed: code=%d resp=%+v", exitCode, resp)
	}

	// Commit on feature branch and check UNMERGED_COMMIT relative to baseBranch=main
	writeFile(t, filepath.Join(wtDir, "extra.go"), "package main\n")
	runGit(t, wtDir, "add", "extra.go")
	runGit(t, wtDir, "commit", "-m", "feature work")
	featCommit := runGit(t, wtDir, "rev-parse", "HEAD")
	exitCode, _, _ = runSyspec(t, wtDir, "mark", "--spec", "specs/auth.md", "--commit", featCommit, "--json")
	if exitCode != 0 {
		t.Fatalf("mark in feature worktree failed")
	}
	exitCode, resp, _ = runSyspec(t, wtDir, "drift", "--json")
	if !hasSignal(findSpec(t, resp, "specs/auth.md"), errs.StatusUnmergedCommit) {
		t.Fatalf("expected UNMERGED_COMMIT signal on feature branch, got %+v", findSpec(t, resp, "specs/auth.md"))
	}

	// Init code-b tracking main branch, then update upstream specs & force-push to trigger REF_DIVERGED
	exitCode, _, _ = runSyspec(t, codeB, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/auth.md", "--json")
	if exitCode != 0 {
		t.Fatalf("codeB init failed")
	}
	codeBHead := runGit(t, codeB, "rev-parse", "HEAD")
	exitCode, _, _ = runSyspec(t, codeB, "mark", "--spec", "specs/auth.md", "--commit", codeBHead, "--json")
	if exitCode != 0 {
		t.Fatalf("codeB mark failed")
	}

	// Fast-forward upstream update -> drift --fetch must detect updateAvailable without mutating resolvedCommit
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "# Auth Spec v2\nOAuth2 required.\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "update auth v2")
	runGit(t, specsWork, "push", "origin", "main")

	exitCode, resp, _ = runSyspec(t, codeB, "drift", "--fetch", "--json")
	if exitCode != 0 || resp.Data["updateAvailable"] != true || resp.Data["refDiverged"] != false {
		t.Fatalf("expected updateAvailable=true refDiverged=false, got %+v", resp.Data)
	}

	// Now rewrite upstream main (non-fast-forward force push) -> drift --fetch --fail-on-drift must report refDiverged=true and exit 2
	runGit(t, specsWork, "reset", "--hard", "HEAD~1")
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "# Auth Spec rewritten\n")
	runGit(t, specsWork, "commit", "--amend", "-a", "-m", "rewritten history")
	runGit(t, specsWork, "push", "--force", "origin", "main")

	exitCode, resp, _ = runSyspec(t, codeB, "drift", "--fetch", "--fail-on-drift", "--json")
	if exitCode != errs.ExitDrift || resp.Data["refDiverged"] != true {
		t.Fatalf("expected REF_DIVERGED exit 2, got code=%d data=%+v", exitCode, resp.Data)
	}
}

func TestEmbeddedIsolationDirtyStatesAndMigration(t *testing.T) {
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "code")
	remoteBare := filepath.Join(tmp, "remote-specs.git")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "init code")
	headSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	// Init embedded mode
	exitCode, resp, _ := runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	if exitCode != 0 || !resp.OK {
		t.Fatalf("embedded init failed: %+v", resp)
	}

	// Verify .specs/ added to parent .gitignore
	gi, _ := os.ReadFile(filepath.Join(codeDir, ".gitignore"))
	if !strings.Contains(string(gi), ".specs/") {
		t.Fatalf("parent .gitignore missing .specs/: %s", string(gi))
	}

	// Add spec inside isolated embedded repo
	specsDir := filepath.Join(codeDir, ".specs")
	runGit(t, specsDir, "config", "user.name", "Test User")
	runGit(t, specsDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(specsDir, "api.md"), "# API v1\n")
	runGit(t, specsDir, "add", ".")
	runGit(t, specsDir, "commit", "-m", "add api spec")

	// Mark api.md
	exitCode, _, _ = runSyspec(t, codeDir, "mark", "--spec", "api.md", "--commit", headSHA, "--json")
	if exitCode != 0 {
		t.Fatalf("embedded mark failed")
	}

	// Create untracked file in embedded specs only -> specsDirty.dirty=true while codeRepoDirty reflects only code repo
	writeFile(t, filepath.Join(specsDir, "scratch.tmp"), "temp\n")
	exitCode, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if exitCode != 0 {
		t.Fatalf("embedded drift failed: %+v", resp)
	}
	specsDirty, _ := resp.Data["specsDirty"].(map[string]any)
	if specsDirty == nil || specsDirty["dirty"] != true || specsDirty["hasUntracked"] != true {
		t.Fatalf("expected specsDirty.hasUntracked=true, got %+v", resp.Data["specsDirty"])
	}

	// Migrate embedded -> remote preserving mappings!
	if err := os.MkdirAll(remoteBare, 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, remoteBare, "init", "--bare")
	runGit(t, specsDir, "remote", "add", "origin", remoteBare)
	runGit(t, specsDir, "push", "origin", "main")

	exitCode, resp, _ = runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", remoteBare, "--ref", "main", "--json")
	if exitCode != 0 || !resp.OK || resp.Data["migrated"] != true || resp.Data["preservedMappings"] != float64(1) {
		t.Fatalf("migration embedded->remote failed: code=%d resp=%+v", exitCode, resp)
	}
	exitCode, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if exitCode != 0 {
		t.Fatalf("expected ALIGNED after migration, got code=%d resp=%+v", exitCode, resp)
	}
}

func TestDriftStatesMovedRemovedFilterShiftRevertOrphanedAndMerge(t *testing.T) {
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "core.go"), "package main\nvar X = 1\n")
	writeFile(t, filepath.Join(codeDir, "shared.go"), "package main\nvar Shared = 1\n// l3\n// l4\n// l5\n// l6\n// l7\n// l8\n// l9\nvar SharedFooter = 1\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "base commit")

	exitCode, _, _ := runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--shared-files", "shared.go", "--json")
	if exitCode != 0 {
		t.Fatal("init failed")
	}
	specsDir := filepath.Join(codeDir, ".specs")
	runGit(t, specsDir, "config", "user.name", "Test User")
	runGit(t, specsDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(specsDir, "move-me.md"), "Unique content for move detection\n")
	writeFile(t, filepath.Join(specsDir, "remove-me.md"), "Will be deleted\n")
	writeFile(t, filepath.Join(specsDir, "shift.md"), "Tracked for code shift and revert\n")
	runGit(t, specsDir, "add", ".")
	runGit(t, specsDir, "commit", "-m", "seed specs")

	// Commit implementing shift.md touching both core.go and line 2 of shared.go
	writeFile(t, filepath.Join(codeDir, "core.go"), "package main\nvar X = 2\n")
	writeFile(t, filepath.Join(codeDir, "shared.go"), "package main\nvar Shared = 2\n// l3\n// l4\n// l5\n// l6\n// l7\n// l8\n// l9\nvar SharedFooter = 1\n")
	runGit(t, codeDir, "add", "core.go", "shared.go")
	runGit(t, codeDir, "commit", "-m", "impl shift")
	shiftCommit := runGit(t, codeDir, "rev-parse", "HEAD")

	// Mark all three (keep .syspec.json uncommitted so later `git reset --hard` preserves it for COMMIT_ORPHANED test)
	for _, sp := range []string{"move-me.md", "remove-me.md", "shift.md"} {
		c, r, _ := runSyspec(t, codeDir, "mark", "--spec", sp, "--commit", shiftCommit, "--no-commit", "--json")
		if c != 0 {
			t.Fatalf("mark %s failed: %+v", sp, r)
		}
	}

	// 1. Pure rename -> SPEC_MOVED; delete -> SPEC_REMOVED
	_ = os.Rename(filepath.Join(specsDir, "move-me.md"), filepath.Join(specsDir, "moved.md"))
	_ = os.Remove(filepath.Join(specsDir, "remove-me.md"))

	// 2. Touch only shared.go on distant line 10 -> should NOT trigger CODE_SHIFTED yet and won't conflict with revert
	writeFile(t, filepath.Join(codeDir, "shared.go"), "package main\nvar Shared = 2\n// l3\n// l4\n// l5\n// l6\n// l7\n// l8\n// l9\nvar SharedFooter = 2\n")
	runGit(t, codeDir, "add", "shared.go")
	runGit(t, codeDir, "commit", "-m", "touch shared only")

	_, resp, _ := runSyspec(t, codeDir, "drift", "--json")
	if hasSignal(findSpec(t, resp, "shift.md"), errs.StatusCodeShifted) {
		t.Fatalf("shared.go should not trigger CODE_SHIFTED")
	}

	// 3. Revert shiftCommit -> triggers both CODE_SHIFTED (core.go touched) and REVERTED_COMMIT
	runGit(t, codeDir, "revert", "--no-edit", shiftCommit)
	exitCode, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if exitCode != errs.ExitDrift {
		t.Fatalf("expected exit 2, got %d", exitCode)
	}
	movedItem := findSpec(t, resp, "move-me.md")
	if movedItem["status"] != errs.StatusSpecMoved || movedItem["toPath"] != "moved.md" {
		t.Fatalf("expected SPEC_MOVED -> moved.md, got %+v", movedItem)
	}
	removedItem := findSpec(t, resp, "remove-me.md")
	if removedItem["status"] != errs.StatusSpecRemoved {
		t.Fatalf("expected SPEC_REMOVED, got %+v", removedItem)
	}
	shiftItem := findSpec(t, resp, "shift.md")
	if !hasSignal(shiftItem, errs.StatusCodeShifted) || !hasSignal(shiftItem, errs.StatusRevertedCommit) {
		t.Fatalf("expected CODE_SHIFTED and REVERTED_COMMIT signals, got %+v", shiftItem)
	}

	// 4. Filter change -> FILTER_CHANGED
	exitCode, _, _ = runSyspec(t, codeDir, "init", "--exclude", "**/*.draft", "--json")
	if exitCode != 0 {
		t.Fatalf("re-init with new exclude failed")
	}
	_, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if findSpec(t, resp, "shift.md")["status"] != errs.StatusFilterChanged {
		t.Fatalf("expected FILTER_CHANGED, got %+v", findSpec(t, resp, "shift.md"))
	}

	// 5. Merge commit + --files override
	runGit(t, codeDir, "checkout", "-b", "side")
	writeFile(t, filepath.Join(codeDir, "side.go"), "package main\n")
	runGit(t, codeDir, "add", "side.go")
	runGit(t, codeDir, "commit", "-m", "side work")
	runGit(t, codeDir, "checkout", "main")
	runGit(t, codeDir, "merge", "--no-ff", "-m", "merge side", "side")
	mergeSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	exitCode, resp, _ = runSyspec(t, codeDir, "mark", "--spec", "shift.md", "--commit", mergeSHA, "--files", "side.go", "--no-commit", "--json")
	if exitCode != 0 || resp.Data["mergeCommit"] != true {
		t.Fatalf("merge commit mark failed: code=%d resp=%+v", exitCode, resp)
	}

	// 6. COMMIT_ORPHANED after resetting HEAD before mergeSHA
	runGit(t, codeDir, "reset", "--hard", "HEAD~1")
	exitCode, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if exitCode != errs.ExitDrift || findSpec(t, resp, "shift.md")["status"] != errs.StatusCommitOrphaned {
		t.Fatalf("expected COMMIT_ORPHANED, got code=%d item=%+v", exitCode, findSpec(t, resp, "shift.md"))
	}
}

func TestEdgeContextsUnbornDetachedShallowSparseNotARepo(t *testing.T) {
	tmp := t.TempDir()

	// 1. NOT_A_GIT_REPO
	nonRepo := filepath.Join(tmp, "plain-dir")
	_ = os.MkdirAll(nonRepo, 0755)
	code, resp, _ := runSyspec(t, nonRepo, "drift", "--json")
	if code != errs.ExitError || resp.Error == nil || resp.Error.Code != errs.ErrNotAGitRepo {
		t.Fatalf("expected NOT_A_GIT_REPO, got code=%d resp=%+v", code, resp)
	}

	// 2. UNBORN_HEAD: init succeeds with warning, mark fails with UNBORN_HEAD
	unborn := filepath.Join(tmp, "unborn")
	initGitRepo(t, unborn)
	code, resp, _ = runSyspec(t, unborn, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	if code != 0 || !hasWarning(resp.Warnings, errs.WarnUnbornHead) {
		t.Fatalf("expected init on unborn repo with UNBORN_HEAD warning, got code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, unborn, "mark", "--spec", "a.md", "--commit", "HEAD", "--json")
	if code != errs.ExitError || resp.Error == nil || resp.Error.Code != errs.ErrUnbornHead {
		t.Fatalf("expected mark UNBORN_HEAD error, got code=%d resp=%+v", code, resp)
	}

	// 3. DETACHED_HEAD + SHALLOW_HISTORY
	origin := filepath.Join(tmp, "origin")
	initGitRepo(t, origin)
	writeFile(t, filepath.Join(origin, "a.go"), "v1\n")
	runGit(t, origin, "add", ".")
	runGit(t, origin, "commit", "-m", "c1")
	oldCommit := runGit(t, origin, "rev-parse", "HEAD")

	specsBare := filepath.Join(tmp, "shallow-specs.git")
	_ = os.MkdirAll(specsBare, 0755)
	runGit(t, specsBare, "init", "--bare")
	specsW := filepath.Join(tmp, "shallow-specs-w")
	initGitRepo(t, specsW)
	runGit(t, specsW, "remote", "add", "origin", specsBare)
	writeFile(t, filepath.Join(specsW, "s.md"), "spec\n")
	runGit(t, specsW, "add", ".")
	runGit(t, specsW, "commit", "-m", "spec1")
	runGit(t, specsW, "push", "origin", "main")

	code, _, _ = runSyspec(t, origin, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--json")
	if code != 0 {
		t.Fatal("origin init failed")
	}
	code, _, _ = runSyspec(t, origin, "mark", "--spec", "s.md", "--commit", oldCommit, "--json")
	if code != 0 {
		t.Fatal("origin mark failed")
	}
	runGit(t, origin, "add", ".syspec.json", "AGENTS.md")
	runGit(t, origin, "commit", "-m", "c2")
	writeFile(t, filepath.Join(origin, "a.go"), "v3\n")
	runGit(t, origin, "add", "a.go")
	runGit(t, origin, "commit", "-m", "c3")

	// Shallow clone depth=1 drops oldCommit -> must report SHALLOW_HISTORY (not COMMIT_ORPHANED!)
	shallowDir := filepath.Join(tmp, "shallow-clone")
	runGit(t, tmp, "clone", "--depth", "1", "file:///"+filepath.ToSlash(origin), shallowDir)
	// Also test DETACHED_HEAD on shallow clone
	shallowHead := runGit(t, shallowDir, "rev-parse", "HEAD")
	runGit(t, shallowDir, "checkout", "--detach", shallowHead)

	code, resp, _ = runSyspec(t, shallowDir, "drift", "--json")
	if code != 0 {
		t.Fatalf("shallow drift failed: %+v", resp)
	}
	if !hasWarning(resp.Warnings, errs.WarnDetachedHead) {
		t.Fatalf("expected DETACHED_HEAD warning, got %+v", resp.Warnings)
	}
	if findSpec(t, resp, "s.md")["status"] != errs.StatusShallowHistory {
		t.Fatalf("expected SHALLOW_HISTORY instead of COMMIT_ORPHANED, got %+v", findSpec(t, resp, "s.md"))
	}

	// 4. SPARSE_CHECKOUT_ACTIVE in embedded specs repo -> missing on disk but present in tree must NOT emit SPEC_REMOVED
	sparseCode := filepath.Join(tmp, "sparse-code")
	initGitRepo(t, sparseCode)
	writeFile(t, filepath.Join(sparseCode, "main.go"), "package main\n")
	runGit(t, sparseCode, "add", ".")
	runGit(t, sparseCode, "commit", "-m", "init")
	scHead := runGit(t, sparseCode, "rev-parse", "HEAD")

	runSyspec(t, sparseCode, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	spDir := filepath.Join(sparseCode, ".specs")
	runGit(t, spDir, "config", "user.name", "Test User")
	runGit(t, spDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(spDir, "a.md"), "spec A\n")
	writeFile(t, filepath.Join(spDir, "b.md"), "spec B\n")
	runGit(t, spDir, "add", ".")
	runGit(t, spDir, "commit", "-m", "two specs")

	runSyspec(t, sparseCode, "mark", "--spec", "a.md", "--commit", scHead, "--json")
	runSyspec(t, sparseCode, "mark", "--spec", "b.md", "--commit", scHead, "--json")

	// Enable sparse-checkout excluding b.md (Git 2.20+ compatible method)
	runGit(t, spDir, "config", "core.sparseCheckout", "true")
	writeFile(t, filepath.Join(spDir, ".git", "info", "sparse-checkout"), "a.md\n")
	runGit(t, spDir, "read-tree", "-mu", "HEAD")

	code, resp, _ = runSyspec(t, sparseCode, "drift", "--fail-on-drift", "--json")
	if code != 0 {
		t.Fatalf("sparse-checkout triggered false drift: code=%d resp=%+v", code, resp)
	}
	if !hasWarning(resp.Warnings, errs.WarnSparseCheckoutActive) {
		t.Fatalf("expected SPARSE_CHECKOUT_ACTIVE warning, got %+v", resp.Warnings)
	}
	if findSpec(t, resp, "b.md")["status"] == errs.StatusSpecRemoved {
		t.Fatalf("b.md must not be reported as SPEC_REMOVED under sparse-checkout")
	}
}

func TestProposeHybridAndOpenProposalsAndPreFlightGuards(t *testing.T) {
	tmp := t.TempDir()
	specsBare := filepath.Join(tmp, "specs.git")
	specsWork := filepath.Join(tmp, "specs-work")
	codeDir := filepath.Join(tmp, "code")

	_ = os.MkdirAll(specsBare, 0755)
	runGit(t, specsBare, "init", "--bare")

	initGitRepo(t, specsWork)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "# Auth v1\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "v1")
	runGit(t, specsWork, "push", "origin", "main")

	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "auth.go"), "package main\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "init")
	headSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--json")
	runSyspec(t, codeDir, "mark", "--spec", "specs/auth.md", "--commit", headSHA, "--json")

	// 1. Propose in remote mode with --content-file (created)
	proposedFile := filepath.Join(tmp, "proposed-auth.md")
	writeFile(t, proposedFile, "# Auth v1.1\nClarified token refresh.\n")

	code, resp, _ := runSyspec(t, codeDir, "propose", "--spec", "specs/auth.md", "--content-file", proposedFile, "--message", "clarify refresh", "--create-pr", "--json")
	if code != 0 || !resp.OK || resp.Data["action"] != "created" {
		t.Fatalf("remote propose create failed: code=%d resp=%+v", code, resp)
	}
	if resp.Data["degradedCode"] != errs.ErrPRCLIUnavailable {
		t.Fatalf("expected graceful PR_CLI_UNAVAILABLE degradation, got %+v", resp.Data)
	}

	// 2. Anti-loop: drift --json must report openProposals
	code, driftResp, _ := runSyspec(t, codeDir, "drift", "--json")
	if code != 0 {
		t.Fatalf("drift after propose failed")
	}
	openProps, _ := driftResp.Data["openProposals"].([]any)
	if len(openProps) != 1 {
		t.Fatalf("expected 1 openProposal for cross-session anti-loop, got %+v", openProps)
	}

	// 2b. Propose a brand-new spec file with --new in remote mode
	newSpecFile := filepath.Join(tmp, "new-spec.md")
	writeFile(t, newSpecFile, "# Brand New Spec\nProposed via --new.\n")
	code, resp, _ = runSyspec(t, codeDir, "propose", "--new", "--spec", "specs/new-feature.md", "--content-file", newSpecFile, "--message", "propose new feature spec", "--json")
	if code != 0 || !resp.OK || resp.Data["action"] != "created" || resp.Data["specPath"] != "specs/new-feature.md" {
		t.Fatalf("propose --new failed: code=%d resp=%+v", code, resp)
	}
	code, driftResp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 {
		t.Fatalf("drift after propose --new failed")
	}
	openProps, _ = driftResp.Data["openProposals"].([]any)
	if len(openProps) != 2 {
		t.Fatalf("expected 2 openProposals after propose --new, got %+v", openProps)
	}

	// 3. Updating same proposal -> action="updated"
	writeFile(t, proposedFile, "# Auth v1.2\nAdded expiry detail.\n")
	code, resp, _ = runSyspec(t, codeDir, "propose", "--spec", "specs/auth.md", "--content-file", proposedFile, "--message", "add expiry", "--json")
	if code != 0 || resp.Data["action"] != "updated" {
		t.Fatalf("expected action=updated on second propose, got code=%d resp=%+v", code, resp)
	}

	// 4. Upstream spec changed -> UPSTREAM_SPEC_CHANGED
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "# Auth v2 upstream conflict\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "upstream change")
	runGit(t, specsWork, "push", "origin", "main")

	code, resp, _ = runSyspec(t, codeDir, "propose", "--spec", "specs/auth.md", "--content-file", proposedFile, "--fetch", "--json")
	if code != errs.ExitError || resp.Error == nil || resp.Error.Code != errs.CodeUpstreamSpecChanged {
		t.Fatalf("expected UPSTREAM_SPEC_CHANGED, got code=%d resp=%+v", code, resp)
	}

	// 5. Embedded hybrid local edits + SPECS_WORKTREE_BUSY guard
	embCode := filepath.Join(tmp, "emb-code")
	initGitRepo(t, embCode)
	writeFile(t, filepath.Join(embCode, "main.go"), "package main\n")
	runGit(t, embCode, "add", ".")
	runGit(t, embCode, "commit", "-m", "init")
	eHead := runGit(t, embCode, "rev-parse", "HEAD")

	runSyspec(t, embCode, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	spDir := filepath.Join(embCode, ".specs")
	runGit(t, spDir, "config", "user.name", "Test User")
	runGit(t, spDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(spDir, "doc.md"), "v1\n")
	runGit(t, spDir, "add", ".")
	runGit(t, spDir, "commit", "-m", "v1")
	runSyspec(t, embCode, "mark", "--spec", "doc.md", "--commit", eHead, "--json")

	// Simulate in-progress merge in embedded specs repo -> SPECS_WORKTREE_BUSY
	writeFile(t, filepath.Join(spDir, ".git", "MERGE_HEAD"), "0000000000000000000000000000000000000000\n")
	code, resp, _ = runSyspec(t, embCode, "propose", "--spec", "doc.md", "--json")
	if code != errs.ExitError || resp.Error == nil || resp.Error.Code != errs.ErrSpecsWorktreeBusy {
		t.Fatalf("expected SPECS_WORKTREE_BUSY, got code=%d resp=%+v", code, resp)
	}
	_ = os.Remove(filepath.Join(spDir, ".git", "MERGE_HEAD"))

	// Now edit doc.md locally in embedded repo and run propose WITHOUT --content-file (hybrid local capture!)
	writeFile(t, filepath.Join(spDir, "doc.md"), "v1 with local edit\n")
	code, resp, _ = runSyspec(t, embCode, "propose", "--spec", "doc.md", "--push", "--json")
	if code != 0 || !resp.OK || resp.Data["action"] != "created" || resp.Data["degradedCode"] != errs.ErrPushFailed {
		t.Fatalf("embedded hybrid local propose failed: code=%d resp=%+v", code, resp)
	}
}

func TestNativeGitSubcommandAndHookInterrupted(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0755)
	binName := "git-syspec"
	if runtime.GOOS == "windows" {
		binName = "git-syspec.exe"
	}
	binPath := filepath.Join(binDir, binName)

	// Build standalone binary into temp PATH
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/git-syspec")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// Invoke via native Git subcommand: `git syspec version --json`
	subCmd := exec.Command("git", "syspec", "version", "--json")
	subCmd.Dir = tmp
	subCmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stdout, stderr bytes.Buffer
	subCmd.Stdout = &stdout
	subCmd.Stderr = &stderr
	if err := subCmd.Run(); err != nil {
		t.Fatalf("native `git syspec version --json` failed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	var verResp jsonResp
	if err := json.Unmarshal(stdout.Bytes(), &verResp); err != nil {
		t.Fatalf("native `git syspec` emitted invalid JSON on stdout: %v\n%s", err, stdout.String())
	}
	if !verResp.OK || verResp.Command != "version" {
		t.Fatalf("unexpected version response: %+v", verResp)
	}

	// Verify HOOK_INTERRUPTED when a local pre-commit hook aborts commit during propose
	codeDir := filepath.Join(tmp, "hook-code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "init")
	headSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	spDir := filepath.Join(codeDir, ".specs")
	runGit(t, spDir, "config", "user.name", "Test User")
	runGit(t, spDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(spDir, "spec.md"), "v1\n")
	runGit(t, spDir, "add", ".")
	runGit(t, spDir, "commit", "-m", "v1")
	runSyspec(t, codeDir, "mark", "--spec", "spec.md", "--commit", headSHA, "--json")

	// Install failing pre-commit hook in embedded specs repo
	hookPath := filepath.Join(spDir, ".git", "hooks", "pre-commit")
	writeFile(t, hookPath, "#!/bin/sh\necho 'pre-commit hook rejected commit' >&2\nexit 1\n")
	_ = os.Chmod(hookPath, 0755)

	writeFile(t, filepath.Join(spDir, "spec.md"), "v2 blocked by hook\n")
	code, resp, _ := runSyspec(t, codeDir, "propose", "--spec", "spec.md", "--json")
	if code != errs.ExitError || resp.Error == nil || resp.Error.Code != errs.ErrHookInterrupted {
		t.Fatalf("expected HOOK_INTERRUPTED from failing pre-commit hook, got code=%d resp=%+v", code, resp)
	}
}

func TestV020ErgonomicsStrictHeuristicsNegationAndEmbeddedNew(t *testing.T) {
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "pkg/shared_ok.go"), "package pkg\nvar A = 1\n")
	writeFile(t, filepath.Join(codeDir, "pkg/critical.go"), "package pkg\nvar B = 1\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "initial")
	headSHA := runGit(t, codeDir, "rev-parse", "HEAD")

	// Global sharedFiles uses pkg/** EXCEPT !pkg/critical.go
	code, _, _ := runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs",
		"--shared-files", "pkg/**,!pkg/critical.go", "--json")
	if code != 0 {
		t.Fatal("init failed")
	}
	spDir := filepath.Join(codeDir, ".specs")
	runGit(t, spDir, "config", "user.name", "Test User")
	runGit(t, spDir, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(spDir, "core.md"), "# Core spec\n")
	runGit(t, spDir, "add", ".")
	runGit(t, spDir, "commit", "-m", "seed spec")

	// Mark with literal --files matching touched files -> must deduplicate files in JSON response
	code, markResp, _ := runSyspec(t, codeDir, "mark", "--spec", "core.md", "--commit", headSHA,
		"--files", "pkg/shared_ok.go,pkg/critical.go", "--json")
	if code != 0 {
		t.Fatalf("mark failed: %+v", markResp)
	}
	filesList, _ := markResp.Data["files"].([]any)
	if len(filesList) != 2 {
		t.Fatalf("expected 2 deduplicated files in mark JSON response, got %+v", filesList)
	}

	// Modify pkg/shared_ok.go -> ignored by pkg/**
	writeFile(t, filepath.Join(codeDir, "pkg/shared_ok.go"), "package pkg\nvar A = 2\n")
	runGit(t, codeDir, "add", "pkg/shared_ok.go")
	runGit(t, codeDir, "commit", "-m", "modify shared")
	code, resp, _ := runSyspec(t, codeDir, "drift", "--fail-on-drift", "--strict-heuristics", "--json")
	if code != 0 || hasSignal(findSpec(t, resp, "core.md"), errs.StatusCodeShifted) {
		t.Fatalf("pkg/shared_ok.go should be ignored by sharedFiles: code=%d resp=%+v", code, resp)
	}

	// Modify pkg/critical.go -> negated by !pkg/critical.go, so triggers CODE_SHIFTED!
	// Non-strict --fail-on-drift exits 0; --fail-on-drift --strict-heuristics exits 2!
	writeFile(t, filepath.Join(codeDir, "pkg/critical.go"), "package pkg\nvar B = 2\n")
	runGit(t, codeDir, "add", "pkg/critical.go")
	runGit(t, codeDir, "commit", "-m", "modify critical")

	code, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if code != 0 || !hasSignal(findSpec(t, resp, "core.md"), errs.StatusCodeShifted) {
		t.Fatalf("expected non-blocking CODE_SHIFTED exit 0 without --strict-heuristics, got code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--strict-heuristics", "--json")
	if code != errs.ExitDrift {
		t.Fatalf("expected exit 2 with --fail-on-drift --strict-heuristics, got code=%d resp=%+v", code, resp)
	}

	// Propose --new in embedded mode + verify auto-filter after merge into specs main
	newContent := filepath.Join(tmp, "new-emb.md")
	writeFile(t, newContent, "# New Embedded Spec\n")
	code, propResp, _ := runSyspec(t, codeDir, "propose", "--new", "--spec", "new-emb.md", "--content-file", newContent, "--json")
	if code != 0 || propResp.Data["action"] != "created" {
		t.Fatalf("embedded propose --new failed: code=%d resp=%+v", code, propResp)
	}
	propBranch, _ := propResp.Data["branch"].(string)

	// Open proposal visible before merge
	_, driftBefore, _ := runSyspec(t, codeDir, "drift", "--json")
	openBefore, _ := driftBefore.Data["openProposals"].([]any)
	if len(openBefore) != 1 {
		t.Fatalf("expected 1 openProposal before merge, got %+v", openBefore)
	}

	// Merge proposal branch into embedded main -> openProposals must auto-filter it out!
	runGit(t, spDir, "merge", "--no-ff", "-m", "merge proposal", propBranch)
	_, driftAfter, _ := runSyspec(t, codeDir, "drift", "--json")
	openAfter, _ := driftAfter.Data["openProposals"].([]any)
	if len(openAfter) != 0 {
		t.Fatalf("expected merged proposal to be auto-filtered from openProposals, got %+v", openAfter)
	}

	// Verify human-readable output (without --json) runs cleanly
	var humanOut, humanErr bytes.Buffer
	app := cli.NewApp(&humanOut, &humanErr, codeDir)
	hCode := app.Run(context.Background(), []string{"drift"})
	if hCode != 0 || !strings.Contains(humanOut.String(), "SPEC PATH") || !strings.Contains(humanOut.String(), "core.md") {
		t.Fatalf("human drift output failed: code=%d out=%s err=%s", hCode, humanOut.String(), humanErr.String())
	}
}

func TestV040WorkflowErgonomicsMarkMergeSyncAndPrune(t *testing.T) {
	tmp := t.TempDir()
	specsBare := filepath.Join(tmp, "specs.git")
	specsWork := filepath.Join(tmp, "specs-work")
	codeDir := filepath.Join(tmp, "code")

	_ = os.MkdirAll(specsBare, 0755)
	runGit(t, specsBare, "init", "--bare")

	initGitRepo(t, specsWork)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)
	writeFile(t, filepath.Join(specsWork, "specs/a.md"), "# Spec A v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/b.md"), "# Spec B v1\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "v1")
	runGit(t, specsWork, "push", "origin", "main")

	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "mod/keep.go"), "package mod\n")
	writeFile(t, filepath.Join(codeDir, "mod/drop.go"), "package mod\n")
	writeFile(t, filepath.Join(codeDir, "watched/base.go"), "package watched\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "c1")
	c1 := runGit(t, codeDir, "rev-parse", "HEAD")

	code, _, _ := runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--json")
	if code != 0 {
		t.Fatal("init failed")
	}

	// 1. Mark specs/a.md on c1 with --watch "watched/**"
	code, _, _ = runSyspec(t, codeDir, "mark", "--spec", "specs/a.md", "--commit", c1, "--files", "mod/keep.go,mod/drop.go", "--watch", "watched/**", "--json")
	if code != 0 {
		t.Fatal("initial mark failed")
	}

	// Delete mod/drop.go and add mod/extra.go, then mark with --files-mode merge -> must keep mod/keep.go, add mod/extra.go, and drop deleted mod/drop.go!
	_ = os.Remove(filepath.Join(codeDir, "mod/drop.go"))
	writeFile(t, filepath.Join(codeDir, "mod/extra.go"), "package mod\n")
	runGit(t, codeDir, "add", "-A")
	runGit(t, codeDir, "commit", "-m", "c2")
	c2 := runGit(t, codeDir, "rev-parse", "HEAD")

	code, markResp, _ := runSyspec(t, codeDir, "mark", "--spec", "specs/a.md", "--commit", c2, "--files", "mod/extra.go", "--files-mode", "merge", "--json")
	if code != 0 || markResp.Data["filesMode"] != "merge" {
		t.Fatalf("mark --files-mode merge failed: code=%d resp=%+v", code, markResp)
	}
	mergedFiles, _ := markResp.Data["files"].([]any)
	if len(mergedFiles) != 2 || mergedFiles[0] != "mod/extra.go" || mergedFiles[1] != "mod/keep.go" {
		t.Fatalf("expected merged [mod/extra.go mod/keep.go] dropping deleted mod/drop.go, got %+v", mergedFiles)
	}

	// 2. Add a brand-new file inside watched/** -> must trigger CODE_SHIFTED via watchedFiles!
	writeFile(t, filepath.Join(codeDir, "watched/brand_new.go"), "package watched\n")
	runGit(t, codeDir, "add", "watched/brand_new.go")
	runGit(t, codeDir, "commit", "-m", "c3 watched")
	_, driftResp, _ := runSyspec(t, codeDir, "drift", "--json")
	if !hasSignal(findSpec(t, driftResp, "specs/a.md"), errs.StatusCodeShifted) {
		t.Fatalf("expected CODE_SHIFTED from watchedFiles glob, got %+v", findSpec(t, driftResp, "specs/a.md"))
	}

	// 3. Create two proposals: one will be merged upstream, one remains open
	pFileA := filepath.Join(tmp, "p-a.md")
	pFileB := filepath.Join(tmp, "p-b.md")
	writeFile(t, pFileA, "# Spec A v2 merged\n")
	writeFile(t, pFileB, "# Spec B v2 still open\n")

	code, propA, _ := runSyspec(t, codeDir, "propose", "--spec", "specs/a.md", "--content-file", pFileA, "--push", "--json")
	if code != 0 {
		t.Fatalf("propose A failed: %+v", propA)
	}
	branchA, _ := propA.Data["branch"].(string)
	patchA, _ := propA.Data["patchPath"].(string)

	code, propB, _ := runSyspec(t, codeDir, "propose", "--spec", "specs/b.md", "--content-file", pFileB, "--push", "--json")
	if code != 0 {
		t.Fatalf("propose B failed: %+v", propB)
	}
	patchB, _ := propB.Data["patchPath"].(string)

	// Merge branchA into specs main upstream
	runGit(t, specsWork, "fetch", "origin")
	runGit(t, specsWork, "merge", "--no-ff", "-m", "merge prop A", "origin/"+branchA)
	runGit(t, specsWork, "push", "origin", "main")

	// 4. Run `git syspec sync --stage --no-prune --json` -> advances resolvedCommit fast-forward while leaving merged proposal for explicit prune dry-run check below
	code, syncResp, _ := runSyspec(t, codeDir, "sync", "--stage", "--no-prune", "--json")
	if code != 0 || syncResp.Data["updated"] != true || syncResp.Data["staged"] != true {
		t.Fatalf("sync failed: code=%d resp=%+v", code, syncResp)
	}

	// 5. Run `git syspec prune --dry-run --json` -> reports A removed, B kept, without deleting patchA yet
	code, dryRes, _ := runSyspec(t, codeDir, "prune", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("prune --dry-run failed: %+v", dryRes)
	}
	remDry, _ := dryRes.Data["removed"].([]any)
	keptDry, _ := dryRes.Data["kept"].([]any)
	if len(remDry) != 1 || len(keptDry) != 1 {
		t.Fatalf("expected 1 removed and 1 kept in dry-run, got %+v", dryRes.Data)
	}
	if _, err := os.Stat(patchA); err != nil {
		t.Fatalf("dry-run deleted patchA!")
	}

	// 6. Run real `git syspec prune --json` -> physically removes patchA, preserves patchB
	code, pruneRes, _ := runSyspec(t, codeDir, "prune", "--json")
	if code != 0 {
		t.Fatalf("prune failed: %+v", pruneRes)
	}
	if _, err := os.Stat(patchA); !os.IsNotExist(err) {
		t.Fatalf("prune did not remove merged patchA")
	}
	if _, err := os.Stat(patchB); err != nil {
		t.Fatalf("prune removed open patchB!")
	}

	// 7. Run `git syspec prune --all --json` -> removes remaining open patchB too
	code, _, _ = runSyspec(t, codeDir, "prune", "--all", "--json")
	if code != 0 {
		t.Fatalf("prune --all failed")
	}
	if _, err := os.Stat(patchB); !os.IsNotExist(err) {
		t.Fatalf("prune --all did not remove patchB")
	}

	// 8. Test REF_DIVERGED protection in `sync` vs `--allow-diverged`
	runGit(t, specsWork, "reset", "--hard", "HEAD~1")
	writeFile(t, filepath.Join(specsWork, "specs/a.md"), "# Rewritten history\n")
	runGit(t, specsWork, "commit", "--amend", "-a", "-m", "force rewritten")
	runGit(t, specsWork, "push", "--force", "origin", "main")

	code, divResp, _ := runSyspec(t, codeDir, "sync", "--json")
	if code != errs.ExitError || divResp.Error == nil || divResp.Error.Code != errs.CodeRefDiverged {
		t.Fatalf("expected REF_DIVERGED error on non-ff sync, got code=%d resp=%+v", code, divResp)
	}

	code, allowResp, _ := runSyspec(t, codeDir, "sync", "--allow-diverged", "--json")
	if code != 0 || allowResp.Data["refDiverged"] != true || allowResp.Data["updated"] != true {
		t.Fatalf("expected sync --allow-diverged to succeed, got code=%d resp=%+v", code, allowResp)
	}
}

func TestV050AgentsMDStandardAndTemplates(t *testing.T) {
	tmp := t.TempDir()

	// 1. Fresh repo with --template standard creates AGENTS.md with 5 AAIF sections + syspec block
	codeA := filepath.Join(tmp, "code-a")
	initGitRepo(t, codeA)
	writeFile(t, filepath.Join(codeA, "main.go"), "package main\n")
	runGit(t, codeA, "add", ".")
	runGit(t, codeA, "commit", "-m", "init")

	code, initResp, _ := runSyspec(t, codeA, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--template", "standard", "--json")
	if code != 0 || !initResp.OK {
		t.Fatalf("init --template standard failed: %+v", initResp)
	}
	agentsRaw, err := os.ReadFile(filepath.Join(codeA, "AGENTS.md"))
	if err != nil {
		t.Fatalf("expected AGENTS.md to be created: %v", err)
	}
	if !strings.Contains(string(agentsRaw), "## 5. Git Workflow, Commit Style & Change Size") {
		t.Fatalf("AGENTS.md missing standard template git section:\n%s", string(agentsRaw))
	}

	// Removing managed block triggers AGENT_BLOCK_MISSING in drift
	writeFile(t, filepath.Join(codeA, "AGENTS.md"), "# Empty without markers\n")
	_, driftResp, _ := runSyspec(t, codeA, "drift", "--json")
	if !hasWarning(driftResp.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("expected AGENT_BLOCK_MISSING warning on AGENTS.md, got %+v", driftResp.Warnings)
	}

	// 2. Legacy repo with existing AGENT.md falls back to AGENT.md cleanly
	codeB := filepath.Join(tmp, "code-b")
	initGitRepo(t, codeB)
	writeFile(t, filepath.Join(codeB, "AGENT.md"), "# Legacy Agent File\n")
	runGit(t, codeB, "add", ".")
	runGit(t, codeB, "commit", "-m", "init legacy")

	code, initB, _ := runSyspec(t, codeB, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--json")
	if code != 0 || !initB.OK {
		t.Fatalf("legacy init failed: %+v", initB)
	}
	if _, err := os.Stat(filepath.Join(codeB, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("should not create AGENTS.md when legacy AGENT.md already exists")
	}
	_, driftB, _ := runSyspec(t, codeB, "drift", "--json")
	if hasWarning(driftB.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("legacy AGENT.md should be recognized without AGENT_BLOCK_MISSING: %+v", driftB.Warnings)
	}

	// 3. Explicit --agent-file custom path + PATH_OUT_OF_BOUNDS rejection
	code, badResp, _ := runSyspec(t, codeB, "init", "--agent-file", "../escape.md", "--json")
	if code != errs.ExitError || badResp.Error == nil || badResp.Error.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS for --agent-file ../escape.md, got code=%d resp=%+v", code, badResp)
	}
	code, customResp, _ := runSyspec(t, codeB, "init", "--agent-file", "docs/AGENTS.md", "--json")
	if code != 0 || !customResp.OK {
		t.Fatalf("init --agent-file docs/AGENTS.md failed: %+v", customResp)
	}
	if _, err := os.Stat(filepath.Join(codeB, "docs", "AGENTS.md")); err != nil {
		t.Fatalf("expected docs/AGENTS.md to be created: %v", err)
	}
}
