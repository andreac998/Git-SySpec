package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/mcp"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestSpec24CanonicalSHA256GoldenVectors(t *testing.T) {
	// 1. Empty stream golden vector (frozen for v1.x)
	emptyRes, err := canon.HashStream(bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	const wantEmpty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if emptyRes.SHA256 != wantEmpty || emptyRes.IsBinary {
		t.Fatalf("empty stream vector drift: got %+v, want %s", emptyRes, wantEmpty)
	}

	// 2. Text LF vs CRLF + UTF-8 BOM equivalence (frozen golden SHA-256)
	lfText := "# Auth Specification\nRequire PKCE.\n"
	crlfBOM := "\xef\xbb\xbf# Auth Specification\r\nRequire PKCE.\r\n"
	wantTextSHA := sha256Hex([]byte(lfText))

	r1, err := canon.HashStream(strings.NewReader(lfText))
	if err != nil {
		t.Fatal(err)
	}
	r2, err := canon.HashStream(strings.NewReader(crlfBOM))
	if err != nil {
		t.Fatal(err)
	}
	if r1.SHA256 != wantTextSHA || r2.SHA256 != wantTextSHA || r1.IsBinary || r2.IsBinary {
		t.Fatalf("text canonicalization vector mismatch: r1=%+v r2=%+v want=%s", r1, r2, wantTextSHA)
	}

	// 3. Binary with NUL byte & CRLF preserved byte-for-byte
	rawBin := []byte{0x00, 0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0xff}
	binRes, err := canon.HashStream(bytes.NewReader(rawBin))
	if err != nil {
		t.Fatal(err)
	}
	wantBinSHA := sha256Hex(rawBin)
	if !binRes.IsBinary || binRes.SHA256 != wantBinSHA {
		t.Fatalf("binary canonicalization vector mismatch: got %+v want=%s", binRes, wantBinSHA)
	}

	// 4. Multi-file directory framing (`<relPath_NFC_POSIX>\0<fileSha256>\n`, sorted NFC)
	// "café" in NFD (`cafe\u0301.md`) must normalize identically to NFC (`caf\u00e9.md`).
	hashA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	mfNFD := canon.HashMultiFile([]canon.FramedFile{
		{RelPath: "z.md", FileSHA256: hashB},
		{RelPath: "cafe\u0301.md", FileSHA256: hashA},
	})
	mfNFC := canon.HashMultiFile([]canon.FramedFile{
		{RelPath: "caf\u00e9.md", FileSHA256: hashA},
		{RelPath: "z.md", FileSHA256: hashB},
	})
	wantMF := sha256Hex([]byte("caf\u00e9.md\x00" + hashA + "\nz.md\x00" + hashB + "\n"))
	if mfNFD != wantMF || mfNFC != wantMF {
		t.Fatalf("multi-file framing vector mismatch: nfd=%s nfc=%s want=%s", mfNFD, mfNFC, wantMF)
	}

	// 5. Git LFS pointer detection
	lfsPointer := "version https://git-lfs.github.com/spec/v1\noid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\nsize 12345\n"
	lfsRes, err := canon.HashStream(strings.NewReader(lfsPointer))
	if err != nil {
		t.Fatal(err)
	}
	if !lfsRes.IsLFSPointer || lfsRes.LFSSize != 12345 {
		t.Fatalf("expected LFS pointer detection, got %+v", lfsRes)
	}
}

func TestSpec24SchemaMatchesConfigStructTags(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "syspec.v1.schema.json"))
	if err != nil {
		t.Fatalf("failed reading syspec.v1.schema.json: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("syspec.v1.schema.json is not valid JSON: %v", err)
	}

	checkStructProps := func(name string, typ reflect.Type, propsObj map[string]any) {
		t.Helper()
		structKeys := make(map[string]bool)
		for i := 0; i < typ.NumField(); i++ {
			tag := typ.Field(i).Tag.Get("json")
			if tag == "" || tag == "-" {
				continue
			}
			key := strings.Split(tag, ",")[0]
			structKeys[key] = true
			if _, ok := propsObj[key]; !ok {
				t.Errorf("struct %s JSON field %q is missing from schemas/syspec.v1.schema.json", name, key)
			}
		}
		for schemaKey := range propsObj {
			if !structKeys[schemaKey] {
				t.Errorf("schema property %q in %s has no matching Go struct field", schemaKey, name)
			}
		}
	}

	rootProps := doc["properties"].(map[string]any)
	checkStructProps("config.Config", reflect.TypeOf(config.Config{}), rootProps)

	specsProps := rootProps["specs"].(map[string]any)["properties"].(map[string]any)
	checkStructProps("config.SpecsConfig", reflect.TypeOf(config.SpecsConfig{}), specsProps)

	filtersProps := specsProps["filters"].(map[string]any)["properties"].(map[string]any)
	checkStructProps("canon.FilterRules", reflect.TypeOf(canon.FilterRules{}), filtersProps)

	mappingProps := rootProps["mappings"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	checkStructProps("config.Mapping", reflect.TypeOf(config.Mapping{}), mappingProps)

	buildingProps := mappingProps["building"].(map[string]any)["properties"].(map[string]any)
	checkStructProps("config.BuildingInfo", reflect.TypeOf(config.BuildingInfo{}), buildingProps)

	historyProps := mappingProps["history"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	checkStructProps("config.HistoryEntry", reflect.TypeOf(config.HistoryEntry{}), historyProps)
}

func TestSpec24InitSchemaMarkRemoveAndJSONContract(t *testing.T) {
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "repo")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "app.go"), "package main\nfunc main(){}\n")
	runGit(t, codeDir, "add", ".")
	runGit(t, codeDir, "commit", "-m", "initial")

	// 1. Fresh init populates `$schema` automatically
	code, resp, rawOut := runSyspec(t, codeDir, "init", "--json")
	if code != errs.ExitOK || !resp.OK {
		t.Fatalf("init failed: code=%d raw=%s", code, rawOut)
	}
	cfg, err := config.Load(codeDir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schema != config.DefaultSchemaURL {
		t.Fatalf("expected fresh init $schema=%q, got %q", config.DefaultSchemaURL, cfg.Schema)
	}
	runGit(t, codeDir, "add", ".syspec.json", ".gitignore", "AGENTS.md")
	runGit(t, codeDir, "commit", "-m", "chore: init syspec")

	// 2. Add 4 specs and mark all aligned (including one that will be renamed to test SPEC_MOVED safety)
	specsDir := filepath.Join(codeDir, ".specs")
	writeFile(t, filepath.Join(specsDir, "alpha.md"), "# Alpha\n")
	writeFile(t, filepath.Join(specsDir, "beta.md"), "# Beta\n")
	writeFile(t, filepath.Join(specsDir, "gamma.md"), "# Gamma\n")
	writeFile(t, filepath.Join(specsDir, "moved.md"), "# Moved Spec\nIdentical content.\n")
	runGit(t, specsDir, "add", ".")
	runGit(t, specsDir, "commit", "-m", "add four specs")

	code, resp, _ = runSyspec(t, codeDir, "mark", "alpha", "beta", "gamma", "moved", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["count"] != float64(4) {
		t.Fatalf("batch mark failed: code=%d resp=%+v", code, resp)
	}

	// 3. Delete alpha.md & beta.md (SPEC_REMOVED) and move moved.md -> relocated/moved.md (SPEC_MOVED)
	if err := os.Remove(filepath.Join(specsDir, "alpha.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(specsDir, "beta.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(specsDir, "relocated"), 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, specsDir, "mv", "moved.md", "relocated/moved.md")
	runGit(t, specsDir, "add", "-A")
	runGit(t, specsDir, "commit", "-m", "delete alpha/beta and rename moved")

	code, resp, rawOut = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if code != errs.ExitDrift || resp.OK || resp.ExitCode != errs.ExitDrift || resp.Data["hasBlockingDrift"] != true {
		t.Fatalf("expected exit 2 blocking SPEC_REMOVED drift, got code=%d raw=%s", code, rawOut)
	}

	// 4. Mutual exclusion & missing arg check on --remove returns exit 1 valid JSON Envelope
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove", "--json")
	if code != errs.ExitError || resp.OK || resp.Error == nil || resp.Error.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for bare --remove, got code=%d raw=%s", code, rawOut)
	}
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove", "alpha", "--commit", "HEAD", "--json")
	if code != errs.ExitError || resp.OK || resp.Error == nil || resp.Error.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for --remove + --commit, got code=%d raw=%s", code, rawOut)
	}

	// 5. `git syspec mark --remove alpha` resolves deleted spec by short name and auto-commits .syspec.json
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove", "alpha", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["count"] != float64(1) || resp.Data["committed"] != true || resp.Data["configDirty"] != false {
		t.Fatalf("mark --remove alpha failed: code=%d raw=%s", code, rawOut)
	}

	// 6. `git syspec mark --remove-missing` removes ONLY SPEC_REMOVED (beta.md), preserving SPEC_MOVED (moved.md)
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove-missing", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["count"] != float64(1) || resp.Data["committed"] != true {
		t.Fatalf("mark --remove-missing failed: code=%d resp=%+v stderr=%s", code, resp, rawOut)
	}
	removedList, _ := resp.Data["removed"].([]any)
	if len(removedList) != 1 || removedList[0] != "beta.md" {
		t.Fatalf("mark --remove-missing should remove only beta.md and preserve SPEC_MOVED moved.md, got: %+v", removedList)
	}

	// 7. Re-running `git syspec mark --remove-missing` is an idempotent no-op (still preserves moved.md)
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove-missing", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["count"] != float64(0) || resp.Data["committed"] == true {
		t.Fatalf("idempotent mark --remove-missing failed: code=%d resp=%+v stderr=%s", code, resp, rawOut)
	}

	// Verify moved.md is still reported as SPEC_MOVED (not silently turned into UNKNOWN)
	code, resp, rawOut = runSyspec(t, codeDir, "drift", "--json")
	foundMoved := false
	if specsList, ok := resp.Data["specs"].([]any); ok {
		for _, rawIt := range specsList {
			it, _ := rawIt.(map[string]any)
			if it["specPath"] == "moved.md" && it["status"] == errs.StatusSpecMoved && it["toPath"] == "relocated/moved.md" {
				foundMoved = true
				break
			}
		}
	}
	if !foundMoved {
		t.Fatalf("expected moved.md to remain SPEC_MOVED -> relocated/moved.md after --remove-missing, got: %+v", resp.Data["specs"])
	}

	// Clean up moved.md explicitly and re-mark relocated/moved.md so drift is 100% aligned
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "--remove", "moved", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["count"] != float64(1) {
		t.Fatalf("explicit mark --remove moved failed: code=%d raw=%s", code, rawOut)
	}
	code, resp, rawOut = runSyspec(t, codeDir, "mark", "relocated/moved.md", "--json")
	if code != errs.ExitOK || !resp.OK {
		t.Fatalf("re-marking relocated/moved.md failed: code=%d raw=%s", code, rawOut)
	}

	// 8. Drift is now clean (exit 0) with gamma.md & relocated/moved.md ALIGNED
	code, resp, rawOut = runSyspec(t, codeDir, "drift", "--fail-on-drift", "--json")
	if code != errs.ExitOK || !resp.OK || resp.Data["hasBlockingDrift"] != false {
		t.Fatalf("expected zero drift after resolving SPEC_REMOVED and SPEC_MOVED, got code=%d raw=%s", code, rawOut)
	}

	// 9. MCP parity: syspec_mark with remove=true removes gamma.md and auto-commits
	var mcpOut, mcpErr bytes.Buffer
	req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"syspec_mark","arguments":{"spec":"gamma","remove":true}}}` + "\n"
	srv := mcp.NewServer(mcp.ServerOptions{
		RepoDir: codeDir,
		Runner:  gitx.NewRunner(),
		Stdin:   strings.NewReader(req),
		Stdout:  &mcpOut,
		Stderr:  &mcpErr,
	})
	if err := srv.Serve(context.Background()); err != nil {
		t.Fatalf("mcp serve failed: %v (stderr=%s)", err, mcpErr.String())
	}
	if !strings.Contains(mcpOut.String(), `gamma.md`) || !strings.Contains(mcpOut.String(), `\"committed\": true`) && !strings.Contains(mcpOut.String(), `"committed":true`) {
		t.Fatalf("expected MCP syspec_mark remove=true to remove gamma.md and commit, got: %s", mcpOut.String())
	}
	cfgAfter, err := config.Load(codeDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgAfter.Mappings) != 1 || cfgAfter.Mappings[0].SpecPath != "relocated/moved.md" {
		t.Fatalf("expected only relocated/moved.md remaining after MCP remove, got %+v", cfgAfter.Mappings)
	}

	// 10. Shell completions (bash, zsh, fish, powershell) include remove-missing
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		c, r, raw := runSyspec(t, codeDir, "completion", sh, "--json")
		if c != 0 || !r.OK {
			t.Fatalf("completion %s failed: rc=%d raw=%s", sh, c, raw)
		}
		script, _ := r.Data["script"].(string)
		needle := "--remove-missing"
		if sh == "fish" {
			needle = "-l remove-missing"
		}
		if !strings.Contains(script, needle) {
			t.Fatalf("completion %s missing %s", sh, needle)
		}
	}

	// 11. CLI ergonomics: `help status` resolves to drift help and `-v` / `-V` report version
	c, r, raw := runSyspec(t, codeDir, "help", "status", "--json")
	if c != 0 || !r.OK || r.Command != "drift" {
		t.Fatalf("help status --json failed: rc=%d raw=%s", c, raw)
	}
	for _, flag := range []string{"-v", "-V"} {
		vc, vr, vraw := runSyspec(t, codeDir, flag, "--json")
		if vc != 0 || !vr.OK || vr.Command != "version" {
			t.Fatalf("version alias %s failed: rc=%d raw=%s", flag, vc, vraw)
		}
	}
}
