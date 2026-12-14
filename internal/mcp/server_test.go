package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestMCPProtocolReadOnlyAndConfinement(t *testing.T) {
	repoDir := t.TempDir()
	otherDir := t.TempDir()

	requests := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"syspec_mark","arguments":{"spec":"a.md","commit":"HEAD"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"syspec_drift","arguments":{"repo":` + jsonQuote(otherDir) + `}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":7,"method":"prompts/get","params":{"name":"align-spec-drift","arguments":{"spec":"specs/01.md"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"unknown/method"}`,
		`{not-valid-json`,
	}

	var stdout, stderr bytes.Buffer
	srv := NewServer(ServerOptions{
		RepoDir:  repoDir,
		ReadOnly: true,
		Version:  "0.6.0-test",
		Stdin:    strings.NewReader(strings.Join(requests, "\n") + "\n"),
		Stdout:   &stdout,
		Stderr:   &stderr,
	})

	if err := srv.Serve(context.Background()); err != nil {
		t.Fatalf("Serve returned error: %v", err)
	}

	// Verify strictly valid JSON-RPC frames on stdout (notification produces no frame -> 9 responses)
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 9 {
		t.Fatalf("expected 9 JSON-RPC responses (no frame for notification), got %d:\n%s", len(lines), stdout.String())
	}

	var resps []map[string]any
	for i, ln := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(ln), &m); err != nil {
			t.Fatalf("line %d is not valid JSON: %v\nline=%q", i, err, ln)
		}
		resps = append(resps, m)
	}

	// id=1 initialize
	initRes := resps[0]["result"].(map[string]any)
	if initRes["protocolVersion"] != ProtocolVersion {
		t.Fatalf("unexpected protocolVersion: %+v", initRes)
	}

	// id=3 tools/list under --read-only must omit mutation tools
	toolsList := resps[2]["result"].(map[string]any)["tools"].([]any)
	for _, rawTool := range toolsList {
		name := rawTool.(map[string]any)["name"].(string)
		if name == "syspec_mark" || name == "syspec_propose" || name == "syspec_sync" || name == "syspec_start" {
			t.Fatalf("mutation tool %s leaked under --read-only", name)
		}
	}

	// id=4 calling syspec_mark under --read-only -> READ_ONLY_MODE
	markRes := resps[3]["result"].(map[string]any)
	if markRes["isError"] != true || !strings.Contains(markRes["content"].([]any)[0].(map[string]any)["text"].(string), errs.ErrReadOnlyMode) {
		t.Fatalf("expected READ_ONLY_MODE error, got %+v", markRes)
	}

	// id=5 calling syspec_drift outside --repo boundary -> PATH_OUT_OF_BOUNDS
	oobRes := resps[4]["result"].(map[string]any)
	if oobRes["isError"] != true || !strings.Contains(oobRes["content"].([]any)[0].(map[string]any)["text"].(string), errs.ErrPathOutOfBounds) {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS error, got %+v", oobRes)
	}

	// id=6 prompts/list & id=7 prompts/get
	if len(resps[5]["result"].(map[string]any)["prompts"].([]any)) != 2 {
		t.Fatalf("expected 2 prompts, got %+v", resps[5])
	}
	if resps[6]["error"] != nil {
		t.Fatalf("prompts/get failed: %+v", resps[6])
	}

	// id=8 unknown method -> -32601
	if int(resps[7]["error"].(map[string]any)["code"].(float64)) != -32601 {
		t.Fatalf("expected -32601 for unknown method, got %+v", resps[7])
	}

	// malformed JSON -> -32700
	if int(resps[8]["error"].(map[string]any)["code"].(float64)) != -32700 {
		t.Fatalf("expected -32700 for malformed JSON, got %+v", resps[8])
	}

	_ = filepath.Clean(repoDir)
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
