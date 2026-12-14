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
)

func TestSpec12CLIDXHelpShowDiffDoctorCompletionFormatsAndSchema(t *testing.T) {
	tmp := t.TempDir()

	// 1. Verify --help / -h and `help <cmd>` across all subcommands (human & --json)
	cmds := []string{"init", "drift", "start", "mark", "propose", "sync", "prune", "show", "diff", "doctor", "completion", "version"}
	for _, c := range cmds {
		code, resp, _ := runSyspec(t, tmp, c, "--help", "--json")
		if code != 0 || !resp.OK || resp.Data["command"] != c {
			t.Fatalf("%s --help --json failed: code=%d resp=%+v", c, code, resp)
		}
		code, resp, _ = runSyspec(t, tmp, "help", c, "--json")
		if code != 0 || !resp.OK || resp.Data["command"] != c {
			t.Fatalf("help %s --json failed: code=%d resp=%+v", c, code, resp)
		}
		var out, errBuf bytes.Buffer
		app := cli.NewApp(&out, &errBuf, tmp)
		if hCode := app.Run(context.Background(), []string{c, "-h"}); hCode != 0 || !strings.Contains(out.String(), "Usage:") {
			t.Fatalf("%s -h human failed: code=%d out=%q", c, hCode, out.String())
		}
	}

	// 2. Verify shell completions (bash, zsh, fish, powershell)
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		code, resp, _ := runSyspec(t, tmp, "completion", sh, "--json")
		if code != 0 || !resp.OK || resp.Data["shell"] != sh {
			t.Fatalf("completion %s --json failed: code=%d resp=%+v", sh, code, resp)
		}
		script, _ := resp.Data["script"].(string)
		if !strings.Contains(script, "git-syspec") {
			t.Fatalf("completion %s missing git-syspec: %q", sh, script)
		}
	}

	// 3. Setup remote specs repo with text file, directory spec, binary file
	specsWork := filepath.Join(tmp, "specs-work")
	specsBare := filepath.Join(tmp, "specs-remote.git")
	initGitRepo(t, specsWork)
	writeFile(t, filepath.Join(specsWork, "specs/api.md"), "# API v1\r\nLine A\r\n")
	writeFile(t, filepath.Join(specsWork, "specs/group/one.md"), "one\n")
	writeFile(t, filepath.Join(specsWork, "specs/group/two.md"), "two\n")
	if err := os.WriteFile(filepath.Join(specsWork, "specs/logo.bin"), []byte{0x00, 0x01, 0x02, 0xFF}, 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, specsWork, "add", ".")
	runGit(t, specsWork, "commit", "-m", "v1 specs")
	v1Commit := runGit(t, specsWork, "rev-parse", "HEAD")
	runGit(t, tmp, "clone", "--bare", specsWork, specsBare)
	runGit(t, specsWork, "remote", "add", "origin", specsBare)

	// Code repo
	codeDir := filepath.Join(tmp, "code")
	initGitRepo(t, codeDir)
	writeFile(t, filepath.Join(codeDir, "api.go"), "package main\nfunc API(){}\n")
	runGit(t, codeDir, "add", "api.go")
	runGit(t, codeDir, "commit", "-m", "implement api v1")

	code, resp, _ := runSyspec(t, codeDir, "init", "--mode", "remote", "--remote", specsBare, "--ref", "main", "--specs", "specs/api.md,specs/group/,specs/logo.bin", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("init failed: %+v", resp)
	}

	// 4. `show` in remote mode (file, directory, binary, max-bytes truncation, PATH_OUT_OF_BOUNDS)
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "specs/api.md", "--json")
	if code != 0 || !resp.OK || resp.Data["content"] != "# API v1\nLine A\n" || resp.Data["isBinary"] != false {
		t.Fatalf("show text file failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "specs/api.md", "--max-bytes", "5", "--json")
	if code != 0 || !resp.OK || resp.Data["truncated"] != true {
		t.Fatalf("show max-bytes truncation failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "specs/logo.bin", "--json")
	if code != 0 || !resp.OK || resp.Data["isBinary"] != true {
		t.Fatalf("show binary file failed: code=%d resp=%+v", code, resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "specs/group/", "--json")
	if code != 0 || !resp.OK || resp.Data["kind"] != "directory" {
		t.Fatalf("show directory spec failed: code=%d resp=%+v", code, resp)
	}
	entries, _ := resp.Data["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("expected 2 manifest entries, got %+v", entries)
	}
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "../secret.md", "--json")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS, got code=%d resp=%+v", code, resp)
	}

	// 5. `diff` on unmapped (UNKNOWN) spec -> diff against empty tree
	code, resp, _ = runSyspec(t, codeDir, "diff", "--spec", "specs/api.md", "--json")
	if code != 0 || !resp.OK || resp.Data["status"] != errs.StatusUnknown || resp.Data["hasChanges"] != true {
		t.Fatalf("diff on UNKNOWN failed: code=%d resp=%+v", code, resp)
	}
	if !strings.Contains(resp.Data["unifiedDiff"].(string), "+# API v1") {
		t.Fatalf("expected empty-tree diff content, got %+v", resp.Data["unifiedDiff"])
	}

	// Mark api.md -> verify specCommitSha stored
	code, resp, _ = runSyspec(t, codeDir, "mark", "--spec", "specs/api.md", "--commit", "HEAD", "--stage", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("mark failed: %+v", resp)
	}
	cfgLoaded, err := config.Load(codeDir)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if cfgLoaded.FindMappingByPath("specs/api.md").SpecCommitSHA != v1Commit {
		t.Fatalf("expected specCommitSha=%s, got %+v", v1Commit, cfgLoaded.FindMappingByPath("specs/api.md"))
	}

	// Push v2 of api.md upstream
	writeFile(t, filepath.Join(specsWork, "specs/api.md"), "# API v2\nLine A\nLine B\n")
	runGit(t, specsWork, "add", "specs/api.md")
	runGit(t, specsWork, "commit", "-m", "v2 api")
	runGit(t, specsWork, "push", "origin", "main")

	// `diff --fetch` using O(1) specCommitSha
	code, resp, _ = runSyspec(t, codeDir, "diff", "--spec", "specs/api.md", "--fetch", "--json")
	if code != 0 || !resp.OK || resp.Data["status"] != errs.StatusSpecDrift || resp.Data["baseCommit"] != v1Commit {
		t.Fatalf("diff --fetch O(1) failed: code=%d resp=%+v", code, resp)
	}
	ud, _ := resp.Data["unifiedDiff"].(string)
	if !strings.Contains(ud, "+# API v2") || !strings.Contains(ud, "+Line B") {
		t.Fatalf("unexpected unifiedDiff:\n%s", ud)
	}

	// Fallback history walk when specCommitSha is cleared (legacy .syspec.json)
	cfgLoaded.FindMappingByPath("specs/api.md").SpecCommitSHA = ""
	cfgLoaded.Schema = "https://raw.githubusercontent.com/andreac998/Git-SySpec/main/schemas/syspec.v1.schema.json"
	if err := config.Save(codeDir, cfgLoaded); err != nil {
		t.Fatalf("save legacy config failed: %v", err)
	}
	code, resp, _ = runSyspec(t, codeDir, "sync", "--json")
	if code != 0 || !resp.OK {
		t.Fatalf("sync failed: %+v", resp)
	}
	code, resp, _ = runSyspec(t, codeDir, "diff", "--spec", "specs/api.md", "--json")
	if code != 0 || !resp.OK || resp.Data["baseCommit"] != v1Commit {
		t.Fatalf("diff fallback history walk failed: code=%d resp=%+v", code, resp)
	}

	// `show --ref` reads older revision zero-checkout
	code, resp, _ = runSyspec(t, codeDir, "show", "--spec", "specs/api.md", "--ref", v1Commit, "--json")
	if code != 0 || !resp.OK || resp.Data["content"] != "# API v1\nLine A\n" {
		t.Fatalf("show --ref v1 failed: code=%d resp=%+v", code, resp)
	}

	// 6. `drift --format markdown`, `--format github`, `--format json`, and mutual exclusion with `--json`
	var mdOut, mdErr bytes.Buffer
	app := cli.NewApp(&mdOut, &mdErr, codeDir)
	if mCode := app.Run(context.Background(), []string{"drift", "--format", "markdown", "--fail-on-drift"}); mCode != errs.ExitDrift {
		t.Fatalf("expected exit 2 on drifted markdown, got %d", mCode)
	}
	if !strings.Contains(mdOut.String(), "| Specification | Status |") || !strings.Contains(mdOut.String(), "`SPEC_DRIFT`") {
		t.Fatalf("markdown drift output invalid:\n%s", mdOut.String())
	}

	var ghOut, ghErr bytes.Buffer
	app = cli.NewApp(&ghOut, &ghErr, codeDir)
	if gCode := app.Run(context.Background(), []string{"drift", "--format", "github", "--fail-on-drift"}); gCode != errs.ExitDrift {
		t.Fatalf("expected exit 2 on drifted github format, got %d", gCode)
	}
	if !strings.Contains(ghOut.String(), "::error file=.syspec.json,title=SPEC_DRIFT::specs/api.md") {
		t.Fatalf("github drift output invalid:\n%s", ghOut.String())
	}

	// Mutual exclusion: --json + --format markdown must emit valid JSON error
	code, resp, _ = runSyspec(t, codeDir, "drift", "--json", "--format", "markdown")
	if code == 0 || resp.Error == nil || resp.Error.Code != errs.ErrInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for --json + --format markdown, got code=%d resp=%+v", code, resp)
	}

	// 7. `doctor` on healthy repo (+ --network)
	code, resp, _ = runSyspec(t, codeDir, "doctor", "--network", "--json")
	if code != 0 || !resp.OK || resp.Data["healthy"] != true {
		t.Fatalf("doctor --network failed: code=%d resp=%+v", code, resp)
	}

	// 8. Validate schemas/syspec.v1.schema.json parses as valid JSON Schema and matches persisted .syspec.json ($schema preserved)
	schemaBytes, err := os.ReadFile(filepath.Join("..", "..", "schemas", "syspec.v1.schema.json"))
	if err != nil {
		t.Fatalf("cannot read schemas/syspec.v1.schema.json: %v", err)
	}
	var schemaDoc map[string]any
	if err := json.Unmarshal(schemaBytes, &schemaDoc); err != nil {
		t.Fatalf("invalid JSON in schemas/syspec.v1.schema.json: %v", err)
	}
	if schemaDoc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected $schema dialect: %v", schemaDoc["$schema"])
	}
	rawCfg, err := os.ReadFile(filepath.Join(codeDir, ".syspec.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCfg), `"$schema": "https://raw.githubusercontent.com/andreac998/Git-SySpec/main/schemas/syspec.v1.schema.json"`) {
		t.Fatalf("expected $schema persisted in .syspec.json, got:\n%s", string(rawCfg))
	}
}
