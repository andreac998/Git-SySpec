package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/cli"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/mcp"
)

func TestSpec21RationalizationRepoScopeStdinAndMCPParity(t *testing.T) {
	tmp := t.TempDir()

	// Create remote bare specs repo with:
	// - a spec targeting THIS code repo
	// - a spec targeting ONLY another repo (should be skipped when repoScope == "this-repo")
	// - a spec with no target repo frontmatter (shared/default, always visible)
	// - a spec targeting both this repo and another repo (always visible)
	specsWork := filepath.Join(tmp, "specs-work")
	specsBare := filepath.Join(tmp, "specs-remote.git")
	initGitRepo(t, specsWork)
	writeFile(t, filepath.Join(specsWork, "specs/01-core.md"), "---\nrepo: https://github.com/example/core-service\n---\n\n# Core Service Spec\n")
	writeFile(t, filepath.Join(specsWork, "specs/02-vscode.md"), "---\nrepo: https://github.com/example/vscode-ext\n---\n\n# VSCode Extension Spec\n")
	writeFile(t, filepath.Join(specsWork, "specs/03-shared.md"), "# Shared Architecture Spec\n")
	writeFile(t, filepath.Join(specsWork, "specs/04-multi.md"), "---\nrepos:\n  - https://github.com/example/core-service\n  - https://github.com/example/mobile-app\n---\n\n# Multi-Repo Contract\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "initial multi-repo specs")
	runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)

	// Create code repo with origin matching https://github.com/example/core-service.git
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	runGit(t, codeDir, "remote", "add", "origin", "https://github.com/example/core-service.git")
	writeFile(t, filepath.Join(codeDir, "core.go"), "package main\nfunc core() {}\n")
	writeFile(t, filepath.Join(codeDir, "shared.go"), "package main\nfunc shared() {}\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "initial code")

	// 1. init --dir specs --this-repo -> specRoots=["specs/**/*"], repoScope="this-repo"
	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--dir", "specs", "--this-repo", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init --dir specs --this-repo failed: code=%d resp=%+v", code, resp)
	}
	cfg, err := config.Load(codeDir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RepoScope != config.RepoScopeThisRepo {
		t.Fatalf("expected repoScope=%q, got %q", config.RepoScopeThisRepo, cfg.RepoScope)
	}
	if len(cfg.Specs.SpecRoots) != 1 || cfg.Specs.SpecRoots[0] != "specs/**/*" {
		t.Fatalf("expected specRoots=['specs/**/*'], got %v", cfg.Specs.SpecRoots)
	}
	runGit(t, codeDir, "add", ".syspec.json", "AGENTS.md")
	runGit(t, codeDir, "commit", "-m", "chore: init syspec")

	// 2. drift respects repoScope="this-repo" (skips 02-vscode.md), while --all-repos includes it
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift failed: code=%d resp=%+v", code, resp)
	}
	if resp.Data["repoScope"] != config.RepoScopeThisRepo {
		t.Fatalf("expected report.repoScope='this-repo', got %v", resp.Data["repoScope"])
	}
	if resp.Data["skippedOtherRepos"] != float64(1) {
		t.Fatalf("expected skippedOtherRepos=1, got %v", resp.Data["skippedOtherRepos"])
	}
	if specsList := resp.Data["specs"].([]any); len(specsList) != 3 {
		t.Fatalf("expected 3 specs under this-repo scope, got %d: %+v", len(specsList), specsList)
	}

	code, resp, _ = runSyspec(t, codeDir, "drift", "--all-repos", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift --all-repos failed: code=%d resp=%+v", code, resp)
	}
	if resp.Data["repoScope"] != config.RepoScopeAll {
		t.Fatalf("expected report.repoScope='all', got %v", resp.Data["repoScope"])
	}
	if specsList := resp.Data["specs"].([]any); len(specsList) != 4 {
		t.Fatalf("expected 4 specs under --all-repos, got %d", len(specsList))
	}

	// Mark the 3 applicable specs -> --this-repo --fail-on-unknown --fail-on-drift MUST pass (exit 0),
	// whereas --all-repos --fail-on-unknown MUST fail (exit 2) due to 02-vscode.md.
	code, resp, _ = runSyspec(t, codeDir, "mark", "01-core", "03-shared", "04-multi", "--files", "core.go", "--commit-config", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("batch mark failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--fail-on-unknown", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("expected exit 0 under this-repo scope when all repo specs aligned, got code=%d resp=%+v", code, resp)
	}
	code, _, _ = runSyspec(t, codeDir, "drift", "--all-repos", "--fail-on-drift", "--fail-on-unknown", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 under --all-repos --fail-on-drift --fail-on-unknown, got %d", code)
	}

	// 3. Default --files-mode is now "merge" (preserves core.go when marking again with shared.go),
	// while explicit --files-mode replace replaces it.
	runGit(t, codeDir, "checkout", "-b", "feat/branch-filter")
	writeFile(t, filepath.Join(codeDir, "shared.go"), "package main\nfunc shared() { _ = 1 }\n")
	runGit(t, codeDir, "add", "shared.go")
	runGit(t, codeDir, "commit", "-m", "feat: update shared")

	code, resp, _ = runSyspec(t, codeDir, "mark", "01-core", "--files", "shared.go", "--commit-config", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("mark with default filesMode failed: code=%d resp=%+v", code, resp)
	}
	if resp.Data["filesMode"] != "merge" {
		t.Fatalf("expected default filesMode='merge', got %v", resp.Data["filesMode"])
	}
	filesRaw, _ := resp.Data["files"].([]any)
	if len(filesRaw) != 2 {
		t.Fatalf("expected default merge to preserve core.go + add shared.go (2 files), got %v", filesRaw)
	}

	// Explicit --files-mode replace drops core.go
	code, resp, _ = runSyspec(t, codeDir, "mark", "01-core", "--files", "shared.go", "--files-mode", "replace", "--commit-config", "--json")
	if code != 0 || !resp.OK || resp.Data["filesMode"] != "replace" {
		t.Fatalf("mark --files-mode replace failed: code=%d resp=%+v", code, resp)
	}
	filesRaw, _ = resp.Data["files"].([]any)
	if len(filesRaw) != 1 || filesRaw[0] != "shared.go" {
		t.Fatalf("expected replace to keep only shared.go, got %v", filesRaw)
	}

	// 4. drift --branch filters specs by branch
	code, resp, _ = runSyspec(t, codeDir, "drift", "--branch", "feat/branch-filter", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift --branch failed: code=%d resp=%+v", code, resp)
	}
	branchSpecs := resp.Data["specs"].([]any)
	if len(branchSpecs) != 1 {
		t.Fatalf("expected 1 spec on feat/branch-filter, got %d: %+v", len(branchSpecs), branchSpecs)
	}
	if branchSpecs[0].(map[string]any)["specPath"] != "specs/01-core.md" {
		t.Fatalf("expected specs/01-core.md on feat/branch-filter, got %+v", branchSpecs[0])
	}

	// 5. propose --new --this-repo --stdin injects canonical YAML frontmatter from stdin without temp files
	var pOut, pErr bytes.Buffer
	app := cli.NewApp(&pOut, &pErr, codeDir)
	app.Stdin = strings.NewReader("# New Feature Spec\n\nImplemented from stdin.\n")
	pCode := app.Run(context.Background(), []string{
		"propose", "--new", "specs/05-stdin.md",
		"--this-repo",
		"--stdin",
		"--message", "spec: add stdin feature",
		"--json",
	})
	var pResp jsonResp
	if err := json.Unmarshal(pOut.Bytes(), &pResp); err != nil {
		t.Fatalf("invalid propose JSON: %v\nstdout=%s\nstderr=%s", err, pOut.String(), pErr.String())
	}
	if pCode != 0 || !pResp.OK || pResp.Data["action"] != "created" {
		t.Fatalf("propose --stdin --this-repo failed: code=%d resp=%+v", pCode, pResp)
	}
	patchPath, _ := pResp.Data["patchPath"].(string)
	patchRaw, rErr := os.ReadFile(patchPath)
	if rErr != nil {
		t.Fatalf("failed reading patch file %s: %v", patchPath, rErr)
	}
	patchBytes := string(patchRaw)
	if !strings.Contains(patchBytes, "repo: https://github.com/example/core-service") || !strings.Contains(patchBytes, "Implemented from stdin.") {
		t.Fatalf("expected canonical repo frontmatter and stdin body in patch, got:\n%s", patchBytes)
	}

	// propose --new with credentialed --repo URL must fail closed
	var badOut, badErr bytes.Buffer
	badApp := cli.NewApp(&badOut, &badErr, codeDir)
	badApp.Stdin = strings.NewReader("# Bad Spec\n")
	badCode := badApp.Run(context.Background(), []string{
		"propose", "--new", "specs/06-bad.md",
		"--repo", "https://user:secret@github.com/example/core-service",
		"--stdin",
		"--json",
	})
	var badResp jsonResp
	_ = json.Unmarshal(badOut.Bytes(), &badResp)
	if badCode == 0 || badResp.Error == nil || badResp.Error.Code != errs.ErrCredentialsInURL {
		t.Fatalf("expected CREDENTIALS_IN_URL_FORBIDDEN, got code=%d resp=%+v", badCode, badResp)
	}

	// 6. MCP parity: syspec_drift (allRepos/branch), syspec_start (commitConfig), syspec_propose (thisRepo + inline content), syspec_sync (commitConfig)
	mcpCall := func(id int, toolName string, args map[string]any) map[string]any {
		t.Helper()
		reqObj := map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      toolName,
				"arguments": args,
			},
		}
		reqBytes, _ := json.Marshal(reqObj)
		var outBuf, errBuf bytes.Buffer
		srv := mcp.NewServer(mcp.ServerOptions{
			RepoDir: codeDir,
			Runner:  gitx.NewRunner(),
			Stdin:   bytes.NewReader(append(reqBytes, '\n')),
			Stdout:  &outBuf,
			Stderr:  &errBuf,
		})
		if err := srv.Serve(context.Background()); err != nil {
			t.Fatalf("mcp serve %s failed: %v stderr=%s", toolName, err, errBuf.String())
		}
		var rpcResp struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(outBuf.Bytes(), &rpcResp); err != nil {
			t.Fatalf("invalid mcp rpc response for %s: %v raw=%s", toolName, err, outBuf.String())
		}
		if rpcResp.Result.IsError || len(rpcResp.Result.Content) == 0 {
			t.Fatalf("mcp tool %s returned error: %s", toolName, outBuf.String())
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &payload); err != nil {
			t.Fatalf("invalid tool payload JSON for %s: %v", toolName, err)
		}
		return payload
	}

	// MCP syspec_drift with branch filter
	mcpDrift := mcpCall(1, "syspec_drift", map[string]any{
		"thisRepo": true,
		"branch":   "feat/branch-filter",
	})
	repMap := mcpDrift["report"].(map[string]any)
	if repMap["skippedOtherRepos"] != float64(1) || len(repMap["specs"].([]any)) != 1 {
		t.Fatalf("unexpected mcp syspec_drift filtered result: %+v", repMap)
	}

	// MCP syspec_start with commitConfig=true
	mcpStart := mcpCall(2, "syspec_start", map[string]any{
		"spec":         "03-shared",
		"commitConfig": true,
	})
	if mcpStart["committed"] != true || mcpStart["configDirty"] != false {
		t.Fatalf("expected mcp syspec_start commitConfig to commit cleanly, got %+v", mcpStart)
	}

	// MCP syspec_propose with thisRepo=true + inline content (no temp file)
	mcpProp := mcpCall(3, "syspec_propose", map[string]any{
		"spec":     "specs/07-mcp.md",
		"new":      true,
		"thisRepo": true,
		"content":  "# MCP Proposed Spec\n",
		"message":  "spec: propose from mcp",
	})
	mcpPatchRaw, rErr := os.ReadFile(mcpProp["patchPath"].(string))
	if rErr != nil {
		t.Fatalf("failed reading mcp patch: %v", rErr)
	}
	mcpPatch := string(mcpPatchRaw)
	if !strings.Contains(mcpPatch, "repo: https://github.com/example/core-service") || !strings.Contains(mcpPatch, "# MCP Proposed Spec") {
		t.Fatalf("expected MCP propose frontmatter + inline content, got:\n%s", mcpPatch)
	}

	// MCP syspec_sync with commitConfig=true
	mcpSync := mcpCall(4, "syspec_sync", map[string]any{
		"commitConfig": true,
	})
	if mcpSync["configDirty"] != false {
		t.Fatalf("expected mcp syspec_sync configDirty=false, got %+v", mcpSync)
	}
}
