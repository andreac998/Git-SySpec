package integration

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var mdLinkRe = regexp.MustCompile(`!?\[[^\]]*\]\(([^)]+)\)`)

// TestSpec17DocsInternalLinksAndBadges verifies zero broken relative Markdown links
// across README.md, CONTRIBUTING.md, docs/, examples/, and skills/, and ensures
// dynamic README badges stay intact (zero hardcoded release strings).
func TestSpec17DocsInternalLinksAndBadges(t *testing.T) {
	root := filepath.Join("..", "..")

	// 1. Check required human-first docs exist
	requiredDocs := []string{
		"README.md",
		"docs/how-it-works.md",
		"docs/adoption-guide.md",
		"docs/edge-cases.md",
		"docs/comparisons.md",
		"docs/quickstart.md",
		"docs/ci-cd.md",
		"docs/mcp.md",
		"docs/agents/README.md",
		"skills/git-syspec/SKILL.md",
		"schemas/syspec.v1.schema.json",
	}
	for _, rel := range requiredDocs {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing required doc %s: %v", rel, err)
		}
	}

	// 2. Verify all 4 dynamic README badges are preserved
	readmeBytes, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeBytes)
	for _, badge := range []string{
		"actions/workflows/ci.yml/badge.svg?branch=main",
		"img.shields.io/github/v/release/andreac998/Git-SySpec",
		"img.shields.io/github/license/andreac998/Git-SySpec",
		"img.shields.io/github/go-mod/go-version/andreac998/Git-SySpec",
	} {
		if !strings.Contains(readme, badge) {
			t.Fatalf("README.md missing dynamic badge %q", badge)
		}
	}

	// 3. Validate all relative Markdown links in README.md, CONTRIBUTING.md, docs/, examples/, skills/
	var mdFiles []string
	for _, top := range []string{"README.md", "CONTRIBUTING.md", "SECURITY.md", "CODE_OF_CONDUCT.md", "CHANGELOG.md"} {
		mdFiles = append(mdFiles, filepath.Join(root, top))
	}
	for _, dir := range []string{"docs", "examples", "skills"} {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, wErr error) error {
			if wErr == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				mdFiles = append(mdFiles, p)
			}
			return nil
		})
	}

	for _, mf := range mdFiles {
		raw, rErr := os.ReadFile(mf)
		if rErr != nil {
			t.Fatalf("read %s failed: %v", mf, rErr)
		}
		// Strip fenced code blocks before checking links
		stripped := stripCodeFences(string(raw))
		matches := mdLinkRe.FindAllStringSubmatch(stripped, -1)
		for _, m := range matches {
			target := strings.TrimSpace(m[1])
			if target == "" ||
				strings.HasPrefix(target, "http://") ||
				strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") ||
				strings.HasPrefix(target, "#") {
				continue
			}
			// Drop optional #anchor or title suffix
			if idx := strings.IndexByte(target, '#'); idx >= 0 {
				target = target[:idx]
			}
			if idx := strings.IndexByte(target, ' '); idx >= 0 {
				target = target[:idx]
			}
			if target == "" {
				continue
			}
			resolved := filepath.Join(filepath.Dir(mf), filepath.FromSlash(target))
			if _, sErr := os.Stat(resolved); sErr != nil {
				t.Errorf("broken markdown link in %s: %q -> %s (%v)", mf, m[1], resolved, sErr)
			}
		}
	}
}

func stripCodeFences(s string) string {
	var out strings.Builder
	inFence := false
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return out.String()
}
