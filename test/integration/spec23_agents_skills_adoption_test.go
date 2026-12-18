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
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestSpec23AgentsSkillsMCPScaffoldingAndStatusAlias(t *testing.T) {
	tmp := t.TempDir()

	// 1. Repo with explicit antigravity (via agy alias), pi, omp, vscode, claude + --mcp
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\nfunc main(){}\n")
	// Pre-create .vscode/mcp.json with an existing server to verify non-destructive merge
	writeFile(t, filepath.Join(codeDir, ".vscode", "mcp.json"), "{\n  \"servers\": {\n    \"existing\": {\"type\": \"stdio\", \"command\": \"echo\"}\n  }\n}\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "initial")

	code, resp, _ := runSyspec(t, codeDir, "init", "--agent-preset", "agy,pi,omp,vscode,claude", "--mcp", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init with new presets + --mcp failed: code=%d resp=%+v", code, resp)
	}

	// Verify all expected rule and native SKILL.md files exist on disk
	mustExist := []string{
		"AGENTS.md",
		"CLAUDE.md",
		".agents/rules/git-syspec.md",
		".agents/skills/git-syspec/SKILL.md",
		".pi/skills/git-syspec/SKILL.md",
		".omp/rules/git-syspec.md",
		".omp/skills/git-syspec/SKILL.md",
		".github/copilot-instructions.md",
		".github/skills/git-syspec/SKILL.md",
		".claude/skills/git-syspec/SKILL.md",
		".vscode/mcp.json",
		".omp/mcp.json",
		".mcp.json",
	}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(codeDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected generated file %s to exist: %v", rel, err)
		}
	}

	// Verify .vscode/mcp.json preserved "existing" and added "git-syspec" under "servers"
	rawVS, _ := os.ReadFile(filepath.Join(codeDir, ".vscode", "mcp.json"))
	var vsDoc map[string]any
	if err := json.Unmarshal(rawVS, &vsDoc); err != nil {
		t.Fatalf("invalid .vscode/mcp.json: %v", err)
	}
	vsServers := vsDoc["servers"].(map[string]any)
	if vsServers["existing"] == nil || vsServers["git-syspec"] == nil {
		t.Fatalf("expected both existing and git-syspec in .vscode/mcp.json, got %+v", vsServers)
	}

	// Verify silent alias `git syspec status` matches `drift` and reports zero AGENT_BLOCK_MISSING warnings
	code, statusResp, _ := runSyspec(t, codeDir, "status", "--json")
	if code != 0 || !statusResp.OK || statusResp.Command != "drift" {
		t.Fatalf("expected `git syspec status` alias to invoke drift cleanly, got code=%d resp=%+v", code, statusResp)
	}
	if hasWarning(statusResp.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("unexpected AGENT_BLOCK_MISSING warning after preset init: %+v", statusResp.Warnings)
	}

	// Remove markers from .omp/skills/git-syspec/SKILL.md -> drift must report AGENT_BLOCK_MISSING
	writeFile(t, filepath.Join(codeDir, ".omp", "skills", "git-syspec", "SKILL.md"), "# Stripped skill\n")
	code, driftWarnResp, _ := runSyspec(t, codeDir, "drift", "--json")
	if code != 0 || !hasWarning(driftWarnResp.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("expected AGENT_BLOCK_MISSING warning when OMP skill markers removed, got code=%d warnings=%+v", code, driftWarnResp.Warnings)
	}

	// Verify Markdown PR format emits updated zero-flag next-step guidance
	writeFile(t, filepath.Join(codeDir, ".specs", "hello.md"), "# Hello v1\n")
	runGit(t, filepath.Join(codeDir, ".specs"), "add", ".")
	runGit(t, filepath.Join(codeDir, ".specs"), "commit", "-m", "add hello")
	runGit(t, codeDir, "add", ".syspec.json", ".gitignore", "AGENTS.md")
	runGit(t, codeDir, "commit", "-m", "track config")
	code, _, _ = runSyspec(t, codeDir, "mark", "hello", "--json")
	if code != 0 {
		t.Fatalf("mark hello failed")
	}
	writeFile(t, filepath.Join(codeDir, ".specs", "hello.md"), "# Hello v2\n")
	runGit(t, filepath.Join(codeDir, ".specs"), "add", ".")
	runGit(t, filepath.Join(codeDir, ".specs"), "commit", "-m", "update hello")

	var mdOut, mdErr bytes.Buffer
	mdCode := cli.NewApp(&mdOut, &mdErr, codeDir).Run(context.Background(), []string{"drift", "--format", "markdown"})
	if mdCode != 0 || !strings.Contains(mdOut.String(), "git syspec diff`") || strings.Contains(mdOut.String(), "--files-mode merge --stage") {
		t.Fatalf("expected updated zero-flag markdown next step, got code=%d:\n%s", mdCode, mdOut.String())
	}

	// 2. Repo with `--agent-preset auto --mcp` and human `Next:` guidance
	autoDir := filepath.Join(tmp, "auto-repo")
	initGitRepo(t, autoDir)
	writeFile(t, filepath.Join(autoDir, "app.go"), "package main\n")
	if err := os.MkdirAll(filepath.Join(autoDir, ".pi"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(autoDir, ".omp"), 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, autoDir, "add", "app.go")
	runGit(t, autoDir, "commit", "-m", "init")

	var hOut, hErr bytes.Buffer
	hCode := cli.NewApp(&hOut, &hErr, autoDir).Run(context.Background(), []string{"init", "--agent-preset", "auto", "--mcp"})
	if hCode != 0 || !strings.Contains(hOut.String(), "Next:") {
		t.Fatalf("expected human init output with Next: guidance, got code=%d out=%s err=%s", hCode, hOut.String(), hErr.String())
	}
	if _, err := os.Stat(filepath.Join(autoDir, ".pi", "skills", "git-syspec", "SKILL.md")); err != nil {
		t.Fatalf("auto preset did not install .pi skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(autoDir, ".omp", "mcp.json")); err != nil {
		t.Fatalf("auto preset + --mcp did not scaffold .omp/mcp.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(autoDir, ".cursor", "rules", "git-syspec.mdc")); !os.IsNotExist(err) {
		t.Fatalf("auto preset should NOT create .cursor files when .cursor/ is absent")
	}
}
