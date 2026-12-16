package gitx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runGitTest(t *testing.T, r *Runner, dir string, args ...string) string {
	t.Helper()
	res, err := r.Run(context.Background(), RunOptions{Dir: dir}, args...)
	if err != nil {
		t.Fatalf("git %v failed in %s: %v\n%s", args, dir, err, res.StderrStr())
	}
	return strings.TrimSpace(res.StdoutStr())
}

func TestHistoryCacheReachabilityModifiedAndRevertDetection(t *testing.T) {
	ctx := context.Background()
	r := NewRunner()
	dir := t.TempDir()

	runGitTest(t, r, dir, "init")
	runGitTest(t, r, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	runGitTest(t, r, dir, "config", "user.name", "Test User")
	runGitTest(t, r, dir, "config", "user.email", "test@example.com")
	runGitTest(t, r, dir, "config", "commit.gpgsign", "false")

	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// c1: base commit
	write("a.txt", "v1\n")
	write("b.txt", "v1\n")
	runGitTest(t, r, dir, "add", ".")
	runGitTest(t, r, dir, "commit", "-m", "c1 base")
	c1 := runGitTest(t, r, dir, "rev-parse", "HEAD")

	// c2: change a.txt (will be reverted via standard git revert message)
	write("a.txt", "v2\n")
	runGitTest(t, r, dir, "add", "a.txt")
	runGitTest(t, r, dir, "commit", "-m", "c2 update a")
	c2 := runGitTest(t, r, dir, "rev-parse", "HEAD")

	// c3: change b.txt (will be manually reverted without revert message -> patch-id detection)
	write("b.txt", "v2\n")
	runGitTest(t, r, dir, "add", "b.txt")
	runGitTest(t, r, dir, "commit", "-m", "c3 update b")
	c3 := runGitTest(t, r, dir, "rev-parse", "HEAD")

	// c4: standard revert of c2
	runGitTest(t, r, dir, "revert", "--no-edit", c2)
	c4 := runGitTest(t, r, dir, "rev-parse", "HEAD")

	// c5: manual inverse of c3 with custom message (tests batch inverse patch-id)
	write("b.txt", "v1\n")
	runGitTest(t, r, dir, "add", "b.txt")
	runGitTest(t, r, dir, "commit", "-m", "manual rollback of b")
	c5 := runGitTest(t, r, dir, "rev-parse", "HEAD")

	headSHA := c5
	hc := r.NewHistoryCache(dir, headSHA, c1)

	// Reachability checks
	if !hc.IsAncestorOfHead(ctx, c1) || !hc.IsAncestorOfHead(ctx, c2) || !hc.IsAncestorOfHead(ctx, headSHA) {
		t.Fatalf("expected c1, c2, HEAD to be reachable from HEAD")
	}
	if hc.IsAncestorOfHead(ctx, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef") {
		t.Fatalf("bogus SHA must not be reachable")
	}

	// Base branch checks (c1 is base, c2 is not in c1)
	if inBase, ok := hc.IsAncestorOfBase(ctx, c1); !ok || !inBase {
		t.Fatalf("expected c1 in base, got (%v, %v)", inBase, ok)
	}
	if inBase, ok := hc.IsAncestorOfBase(ctx, c2); !ok || inBase {
		t.Fatalf("expected c2 NOT in base c1, got (%v, %v)", inBase, ok)
	}

	// Modified files after c2 includes a.txt and b.txt
	mod, err := hc.FilesModifiedAfterCommit(ctx, c2)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mod["a.txt"]; !ok {
		t.Fatalf("expected a.txt in modified files after c2, got %+v", mod)
	}
	if _, ok := mod["b.txt"]; !ok {
		t.Fatalf("expected b.txt in modified files after c2, got %+v", mod)
	}

	// Heuristic 1: message-based revert of c2 -> c4
	revCommit, method, reverted := hc.DetectRevertedCommit(ctx, c2)
	if !reverted || revCommit != c4 || method != "message" {
		t.Fatalf("expected c2 reverted by c4 via message, got (%q, %q, %v)", revCommit, method, reverted)
	}

	// Heuristic 2: batch patch-id revert of c3 -> c5
	revCommit, method, reverted = hc.DetectRevertedCommit(ctx, c3)
	if !reverted || revCommit != c5 || method != "patch-id" {
		t.Fatalf("expected c3 reverted by c5 via patch-id, got (%q, %q, %v)", revCommit, method, reverted)
	}

	// Non-reverted commit c1 must report false
	if _, _, reverted := hc.DetectRevertedCommit(ctx, c1); reverted {
		t.Fatalf("expected c1 not reverted")
	}
	// HEAD itself must report false immediately
	if _, _, reverted := hc.DetectRevertedCommit(ctx, headSHA); reverted {
		t.Fatalf("expected HEAD not reverted")
	}
}
