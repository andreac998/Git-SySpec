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

func TestSpec22ZeroFlagUsabilityAndDefaults(t *testing.T) {
	tmp := t.TempDir()

	// 1. Zero-flag `git syspec init` -> embedded mode in `.specs/`
	embCode := filepath.Join(tmp, "emb-code")
	initGitRepo(t, embCode)
	writeFile(t, filepath.Join(embCode, "main.go"), "package main\nfunc main(){}\n")
	runGit(t, embCode, "add", ".")
	runGit(t, embCode, "commit", "-m", "initial")

	code, resp, _ := runSyspec(t, embCode, "init", "--json")
	if code != 0 || !resp.OK || resp.Data["mode"] != config.ModeEmbedded || resp.Data["embeddedDir"] != ".specs" {
		t.Fatalf("zero-arg init failed: code=%d resp=%+v", code, resp)
	}
	runGit(t, embCode, "add", ".syspec.json", ".gitignore", "AGENTS.md")
	runGit(t, embCode, "commit", "-m", "chore: init syspec")

	// Add specs inside .specs (no --dir needed) and verify zero-flag start -> commit -> mark
	writeFile(t, filepath.Join(embCode, ".specs", "greeting.md"), "# Greeting\nSay Hello.\n")
	writeFile(t, filepath.Join(embCode, ".specs", "second.md"), "# Second\nDo second thing.\n")
	runGit(t, filepath.Join(embCode, ".specs"), "add", ".")
	runGit(t, filepath.Join(embCode, ".specs"), "commit", "-m", "add specs")

	// start auto-commits .syspec.json by default (A2)
	code, resp, _ = runSyspec(t, embCode, "start", "greeting", "--json")
	if code != 0 || !resp.OK || resp.Data["committed"] != true || resp.Data["configDirty"] != false {
		t.Fatalf("zero-flag start auto-commit failed: code=%d resp=%+v", code, resp)
	}

	// Implement code and commit
	writeFile(t, filepath.Join(embCode, "main.go"), "package main\nimport \"fmt\"\nfunc main(){ fmt.Println(\"Hello\") }\n")
	runGit(t, embCode, "add", "main.go")
	runGit(t, embCode, "commit", "-m", "feat: implement greeting")
	codeCommitSHA := runGit(t, embCode, "rev-parse", "HEAD")

	// Zero-arg `git syspec mark` automatically marks active BUILDING spec(s) and auto-commits .syspec.json!
	code, resp, _ = runSyspec(t, embCode, "mark", "--json")
	if code != 0 || !resp.OK || resp.Data["count"] != float64(1) || resp.Data["committed"] != true || resp.Data["commitSha"] != codeCommitSHA {
		t.Fatalf("zero-arg mark failed: code=%d resp=%+v", code, resp)
	}

	// Sequential `git syspec mark second` right after auto-committed `mark` skips `.syspec.json`-only commit and binds codeCommitSHA!
	code, resp, _ = runSyspec(t, embCode, "mark", "second", "--json")
	if code != 0 || !resp.OK || resp.Data["commitSha"] != codeCommitSHA || resp.Data["committed"] != true {
		t.Fatalf("sequential mark should skip config-only commit and bind %s, got code=%d resp=%+v", codeCommitSHA, code, resp)
	}

	// Zero-arg `git syspec mark` when no BUILDING specs exist returns helpful INVALID_ARGUMENT
	code, resp, _ = runSyspec(t, embCode, "mark", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT when zero-arg mark has no BUILDING specs, got code=%d resp=%+v", code, resp)
	}

	// Zero-arg `git syspec diff` when aligned reports hasChanges=false
	code, resp, _ = runSyspec(t, embCode, "diff", "--json")
	if code != 0 || !resp.OK || resp.Data["hasChanges"] != false || resp.Data["count"] != float64(0) {
		t.Fatalf("zero-arg diff when aligned failed: code=%d resp=%+v", code, resp)
	}

	// Modify greeting.md -> zero-arg `git syspec diff` automatically diffs drifted spec!
	writeFile(t, filepath.Join(embCode, ".specs", "greeting.md"), "# Greeting\nSay Hello, World!\n")
	runGit(t, filepath.Join(embCode, ".specs"), "add", ".")
	runGit(t, filepath.Join(embCode, ".specs"), "commit", "-m", "update greeting")

	code, resp, _ = runSyspec(t, embCode, "diff", "--json")
	if code != 0 || !resp.OK || resp.Data["hasChanges"] != true || resp.Data["count"] != float64(1) {
		t.Fatalf("zero-arg diff on drifted spec failed: code=%d resp=%+v", code, resp)
	}
	// Positional `git syspec drift greeting` filters to just greeting.md
	code, resp, _ = runSyspec(t, embCode, "drift", "greeting", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("positional drift filter failed: code=%d resp=%+v", code, resp)
	}
	if specsList := resp.Data["specs"].([]any); len(specsList) != 1 || specsList[0].(map[string]any)["specPath"] != "greeting.md" {
		t.Fatalf("expected positional drift filter to return only greeting.md, got %+v", specsList)
	}

	// 2. Remote repo with non-main default branch (`master`) + 1:N frontmatter + directory spec
	specsWork := filepath.Join(tmp, "remote-specs-work")
	specsBare := filepath.Join(tmp, "remote-specs.git")
	initGitRepo(t, specsWork)
	runGit(t, specsWork, "symbolic-ref", "HEAD", "refs/heads/master")
	writeFile(t, filepath.Join(specsWork, "specs/auth.md"), "---\nrepo: https://github.com/example/app\n---\n\n# Auth v1\n")
	writeFile(t, filepath.Join(specsWork, "specs/other.md"), "---\nrepo: https://github.com/example/other\n---\n\n# Other Service\n")
	writeFile(t, filepath.Join(specsWork, "specs/bundle/api.yaml"), "openapi: 3.1.0\n")
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "initial master specs")
	runGit(t, specsWork, "tag", "v1.0")
	runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)

	remCode := filepath.Join(tmp, "rem-code")
	initGitRepo(t, remCode)
	runGit(t, remCode, "remote", "add", "origin", "https://github.com/example/app.git")
	writeFile(t, filepath.Join(remCode, "app.go"), "package main\nfunc app(){}\n")
	runGit(t, remCode, "add", ".")
	runGit(t, remCode, "commit", "-m", "initial app")

	// Positional `git syspec init <remote-bare> --specs ...`: infers mode=remote, auto-detects pinnedRef=master, defaults repoScope=this-repo (C1)!
	code, resp, _ = runSyspec(t, remCode, "init", specsBare, "--specs", "specs/*.md,specs/bundle/", "--json")
	if code != 0 || !resp.OK || resp.Data["mode"] != config.ModeRemote || resp.Data["pinnedRef"] != "master" {
		t.Fatalf("positional remote init failed: code=%d resp=%+v", code, resp)
	}
	cfg, err := config.Load(remCode)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RepoScope != config.RepoScopeThisRepo {
		t.Fatalf("expected C1 default repoScope='this-repo' on fresh remote init, got %q", cfg.RepoScope)
	}
	runGit(t, remCode, "add", ".syspec.json", "AGENTS.md")
	runGit(t, remCode, "commit", "-m", "chore: init remote syspec")

	// Drift skips other.md automatically under C1 default
	code, resp, _ = runSyspec(t, remCode, "drift", "--json")
	if code != 0 || !resp.OK || resp.Data["skippedOtherRepos"] != float64(1) {
		t.Fatalf("expected C1 default drift to skip 1 other-repo spec, got code=%d resp=%+v", code, resp)
	}

	// Zero-flag directory subfile inspection: both `show specs/bundle/api.yaml` and `show bundle api.yaml` work
	code, resp, _ = runSyspec(t, remCode, "show", "specs/bundle/api.yaml", "--json")
	if code != 0 || !resp.OK || !strings.Contains(resp.Data["content"].(string), "openapi: 3.1.0") {
		t.Fatalf("direct dir/file show failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, remCode, "show", "bundle", "api.yaml", "--json")
	if code != 0 || !resp.OK || !strings.Contains(resp.Data["content"].(string), "openapi: 3.1.0") {
		t.Fatalf("2-positional dir show failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, remCode, "show", "bundle", "../auth.md", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS for 2-positional traversal, got code=%d resp=%+v", code, resp)
	}

	// 3. Propose ergonomics: positional file, implicit piped stdin, auto-repo frontmatter on --new, --create-pr implies push
	draftPath := filepath.Join(tmp, "auth-v2.md")
	writeFile(t, draftPath, "---\nrepo: https://github.com/example/app\n---\n\n# Auth v2\n")
	code, resp, _ = runSyspec(t, remCode, "propose", "auth", draftPath, "--create-pr", "--json")
	if code != 0 || !resp.OK || resp.Data["pushed"] != true || resp.Data["degradedCode"] != errs.ErrPRCLIUnavailable {
		t.Fatalf("propose positional file + --create-pr auto-push failed: code=%d resp=%+v", code, resp)
	}
	propBranch := resp.Data["branch"].(string)
	propPatch := resp.Data["patchPath"].(string)

	// Implicit piped stdin without --stdin + automatic `repo:` frontmatter injection on --new under repoScope=this-repo
	var pOut, pErr bytes.Buffer
	pApp := cli.NewApp(&pOut, &pErr, remCode)
	pApp.Stdin = strings.NewReader("# Payments Spec\n\nPiped without --stdin.\n")
	pCode := pApp.Run(context.Background(), []string{"propose", "specs/payments.md", "--new", "--json"})
	var pResp jsonResp
	_ = json.Unmarshal(pOut.Bytes(), &pResp)
	if pCode != 0 || !pResp.OK || pResp.Data["action"] != "created" {
		t.Fatalf("implicit piped stdin propose --new failed: code=%d resp=%+v", pCode, pResp)
	}
	newPatchRaw, err := os.ReadFile(pResp.Data["patchPath"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(newPatchRaw), "repo: https://github.com/example/app") {
		t.Fatalf("expected auto-injected repo frontmatter on --new under this-repo scope, got:\n%s", string(newPatchRaw))
	}

	// --all-repos opts out of automatic frontmatter on --new
	var sharedOut, sharedErr bytes.Buffer
	sharedApp := cli.NewApp(&sharedOut, &sharedErr, remCode)
	sharedApp.Stdin = strings.NewReader("# Shared Spec\n")
	sCode := sharedApp.Run(context.Background(), []string{"propose", "specs/shared-new.md", "--new", "--all-repos", "--json"})
	var sResp jsonResp
	_ = json.Unmarshal(sharedOut.Bytes(), &sResp)
	if sCode != 0 || !sResp.OK {
		t.Fatalf("propose --new --all-repos failed: code=%d resp=%+v", sCode, sResp)
	}
	sharedPatchRaw, err := os.ReadFile(sResp.Data["patchPath"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sharedPatchRaw), "repo:") {
		t.Fatalf("expected --all-repos to skip frontmatter injection, got:\n%s", string(sharedPatchRaw))
	}

	// 4. Sync positional ref + B1 auto-prune of merged proposal + A2 auto-commit
	runGit(t, specsWork, "fetch", "origin")
	runGit(t, specsWork, "merge", "--no-ff", "-m", "merge auth proposal", "origin/"+propBranch)
	runGit(t, specsWork, "push", "origin", "master")

	// Switch to tag v1.0 via positional ref (no --ref), then back to master via positional ref
	code, resp, _ = runSyspec(t, remCode, "sync", "v1.0", "--json")
	if code != 0 || !resp.OK || resp.Data["pinnedRef"] != "v1.0" || resp.Data["committed"] != true {
		t.Fatalf("positional sync v1.0 failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, remCode, "sync", "master", "--json")
	if code != 0 || !resp.OK || resp.Data["pinnedRef"] != "master" || resp.Data["committed"] != true {
		t.Fatalf("positional sync master failed: code=%d resp=%+v", code, resp)
	}
	// B1: merged auth proposal patch MUST have been pruned automatically by `sync`!
	if _, statErr := os.Stat(propPatch); !os.IsNotExist(statErr) {
		t.Fatalf("expected B1 default sync prune to delete merged patch %s", propPatch)
	}

	// 5. Progressive `--help` output contains Examples & grouped sections, while `--help --json` remains valid
	var hOut, hErr bytes.Buffer
	hCode := cli.NewApp(&hOut, &hErr, remCode).Run(context.Background(), []string{"init", "--help"})
	if hCode != 0 || !strings.Contains(hOut.String(), "Examples:") || !strings.Contains(hOut.String(), "Advanced / Compatibility Options:") {
		t.Fatalf("expected progressive help output for init, got code=%d:\n%s", hCode, hOut.String())
	}

	// 6. MCP parity: syspec_diff without spec and syspec_mark without spec (auto-marking BUILDING + auto-commit)
	code, resp, _ = runSyspec(t, embCode, "start", "greeting", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("start greeting for MCP test failed: %+v", resp)
	}
	mcpCall := func(id int, tool string, args map[string]any) map[string]any {
		t.Helper()
		reqBytes, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": map[string]any{"name": tool, "arguments": args},
		})
		var outBuf, errBuf bytes.Buffer
		srv := mcp.NewServer(mcp.ServerOptions{
			RepoDir: embCode,
			Runner:  gitx.NewRunner(),
			Stdin:   bytes.NewReader(append(reqBytes, '\n')),
			Stdout:  &outBuf,
			Stderr:  &errBuf,
		})
		if err := srv.Serve(context.Background()); err != nil {
			t.Fatalf("mcp %s failed: %v", tool, err)
		}
		var rpcResp struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(outBuf.Bytes(), &rpcResp); err != nil || rpcResp.Result.IsError {
			t.Fatalf("mcp %s returned error: %s", tool, outBuf.String())
		}
		var payload map[string]any
		_ = json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &payload)
		return payload
	}

	diffAll := mcpCall(1, "syspec_diff", map[string]any{})
	if diffAll["hasChanges"] != true || diffAll["count"] != float64(1) {
		t.Fatalf("expected MCP zero-arg syspec_diff to report 1 drifted spec, got %+v", diffAll)
	}
	markAuto := mcpCall(2, "syspec_mark", map[string]any{})
	if markAuto["count"] != float64(1) || markAuto["committed"] != true {
		t.Fatalf("expected MCP zero-arg syspec_mark to auto-mark BUILDING and auto-commit, got %+v", markAuto)
	}
}
