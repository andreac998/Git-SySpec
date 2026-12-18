package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestSpec13MultiAgentPresetsAndMultiFileDriftCheck(t *testing.T) {
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "main.go"), "package main\n")
	runGit(t, codeDir, "add", "main.go")
	runGit(t, codeDir, "commit", "-m", "initial")

	// Init with multiple presets
	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--agent-preset", "copilot,claude,cursor", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init with presets failed: code=%d resp=%+v", code, resp)
	}

	// Verify backward-compatible agentMd AND agentFiles array (rules + native SKILL.md files)
	if resp.Data["agentMd"] == nil {
		t.Fatalf("expected agentMd in init --json response")
	}
	agentFilesResp, _ := resp.Data["agentFiles"].([]any)
	if len(agentFilesResp) != 7 { // AGENTS.md + CLAUDE.md + .github/copilot-instructions.md + .cursor/rules/git-syspec.mdc + 3 native SKILL.md files
		t.Fatalf("expected 7 agentFiles results, got %d: %+v", len(agentFilesResp), agentFilesResp)
	}

	// Verify persisted agentFiles in .syspec.json
	cfg, err := config.Load(codeDir)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if len(cfg.AgentFiles) != 7 {
		t.Fatalf("expected 7 persisted agentFiles, got %v", cfg.AgentFiles)
	}

	// Drift should have zero AGENT_BLOCK_MISSING warnings when all files are intact
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift failed: code=%d resp=%+v", code, resp)
	}
	if hasWarning(resp.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("unexpected AGENT_BLOCK_MISSING warning: %+v", resp.Warnings)
	}

	// Remove managed block from CLAUDE.md -> drift must emit AGENT_BLOCK_MISSING specifically for CLAUDE.md
	if err := os.WriteFile(filepath.Join(codeDir, "CLAUDE.md"), []byte("# Custom CLAUDE.md without markers\n"), 0644); err != nil {
		t.Fatal(err)
	}
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("drift after removing CLAUDE.md block failed: code=%d resp=%+v", code, resp)
	}
	if !hasWarning(resp.Warnings, errs.WarnAgentBlockMissing) {
		t.Fatalf("expected AGENT_BLOCK_MISSING warning for CLAUDE.md, got %+v", resp.Warnings)
	}
}
