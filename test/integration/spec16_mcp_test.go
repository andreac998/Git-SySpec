package integration

import (
	"bufio"
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestSpec16MCPServerSubprocessEndToEnd(t *testing.T) {
	tmp := t.TempDir()

	// Build git-syspec binary into temp dir
	binName := "git-syspec"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(tmp, binName)
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/git-syspec")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed building git-syspec binary: %v\n%s", err, string(out))
	}

	// Setup embedded repo with one spec
	codeDir := filepath.Join(tmp, "repo")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "app.go"), "package main\nfunc main(){}\n")
	runGit(t, codeDir, "add", "app.go")
	runGit(t, codeDir, "commit", "-m", "initial commit")

	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "embedded", "--embedded-dir", ".specs", "--specs", "specs/**/*.md", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init failed: %+v", resp)
	}
	specsDir := filepath.Join(codeDir, ".specs")
	writeFile(t, filepath.Join(specsDir, "specs/hello.md"), "# Hello Spec\nSay hello.\n")
	runGit(t, specsDir, "add", ".")
	runGit(t, specsDir, "commit", "-m", "add hello spec")

	// Launch `git-syspec mcp --repo <codeDir>` via stdio pipes
	cmd := exec.Command(binPath, "mcp", "--repo", codeDir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed starting mcp subprocess: %v", err)
	}

	reader := bufio.NewReader(stdout)
	send := func(req map[string]any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(req)
		if _, wErr := stdin.Write(append(b, '\n')); wErr != nil {
			t.Fatalf("write stdin failed: %v", wErr)
		}
		line, rErr := reader.ReadString('\n')
		if rErr != nil {
			errBytes, _ := io.ReadAll(stderr)
			t.Fatalf("read stdout failed: %v (stderr=%s)", rErr, string(errBytes))
		}
		var out map[string]any
		if uErr := json.Unmarshal([]byte(line), &out); uErr != nil {
			t.Fatalf("invalid JSON-RPC response on stdout: %v\nline=%q", uErr, line)
		}
		return out
	}

	// 1. initialize
	initResp := send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}})
	if initResp["error"] != nil {
		t.Fatalf("initialize error: %+v", initResp)
	}

	// 2. syspec_drift -> hello.md UNKNOWN
	driftResp := send(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "syspec_drift", "arguments": map[string]any{}},
	})
	driftText := driftResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(driftText, errs.StatusUnknown) || !strings.Contains(driftText, "specs/hello.md") {
		t.Fatalf("expected UNKNOWN hello.md in syspec_drift, got:\n%s", driftText)
	}

	// 3. syspec_show -> reads canonical spec content
	showResp := send(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "syspec_show", "arguments": map[string]any{"spec": "specs/hello.md"}},
	})
	showText := showResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(showText, "# Hello Spec") {
		t.Fatalf("expected Hello Spec content in syspec_show, got:\n%s", showText)
	}

	// 4. resources/read syspec://spec/specs/hello.md
	resResp := send(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "resources/read",
		"params": map[string]any{"uri": "syspec://spec/specs/hello.md"},
	})
	resText := resResp["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(resText, "Say hello.") {
		t.Fatalf("expected spec text from resource, got:\n%s", resText)
	}

	// 5. syspec_mark -> marks hello.md ALIGNED
	markResp := send(map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{"name": "syspec_mark", "arguments": map[string]any{"spec": "specs/hello.md", "commit": "HEAD", "stage": true}},
	})
	if markResp["result"].(map[string]any)["isError"] != false {
		t.Fatalf("syspec_mark failed: %+v", markResp)
	}

	// 6. syspec_drift -> now ALIGNED
	driftResp2 := send(map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{"name": "syspec_drift", "arguments": map[string]any{}},
	})
	driftText2 := driftResp2["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(driftText2, errs.StatusAligned) {
		t.Fatalf("expected ALIGNED after syspec_mark, got:\n%s", driftText2)
	}

	// Close stdin -> clean EOF shutdown
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("mcp process exited non-zero on EOF: %v", err)
	}
}
