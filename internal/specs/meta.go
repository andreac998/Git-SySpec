package specs

import (
	"net/url"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/security"
)

const specHeaderPeekBytes = 4096

// CanonicalRepoURL normalizes a Git repository URL (HTTPS, HTTP, SSH, or SCP-style git@host:org/repo)
// into a deterministic canonical identifier without credentials, trailing slashes, or `.git` suffix.
// Returns ("", false) for non-URLs, malformed inputs, or URLs containing embedded credentials.
func CanonicalRepoURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`+"`")
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, " \t\n\r") {
		return "", false
	}

	// Block embedded credentials strictly using security.ValidateRemoteURL
	if err := security.ValidateRemoteURL(s); err != nil {
		return "", false
	}

	// Handle SCP-style SSH URLs: git@github.com:org/repo.git -> https://github.com/org/repo
	if !strings.Contains(s, "://") {
		atIdx := strings.IndexByte(s, '@')
		colonIdx := strings.IndexByte(s, ':')
		if atIdx > 0 && colonIdx > atIdx+1 && colonIdx+1 < len(s) {
			host := strings.ToLower(strings.TrimSpace(s[atIdx+1 : colonIdx]))
			p := strings.Trim(strings.TrimSuffix(strings.TrimSpace(s[colonIdx+1:]), ".git"), "/")
			if host != "" && p != "" && strings.Contains(host, ".") {
				return "https://" + host + "/" + p, true
			}
		}
		return "", false
	}

	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https", "http", "ssh", "git":
	default:
		return "", false
	}
	if u.User != nil {
		// Allow anonymous git@ on ssh:// only (no password, already checked by ValidateRemoteURL)
		if scheme != "ssh" {
			return "", false
		}
	}

	host := strings.ToLower(u.Host)
	p := strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/")
	if p == "" {
		return "", false
	}

	// Normalize ssh:// and git:// to https:// so HTTPS and SSH clones share the exact same canonical repo ID
	outScheme := scheme
	if outScheme == "ssh" || outScheme == "git" {
		outScheme = "https"
	}
	return outScheme + "://" + host + "/" + p, true
}

// ExtractTargetRepos extracts canonical target repository URLs declared in a specification's
// YAML frontmatter (`repo`, `repos`, `repository`, `repositories`, `targetRepos`, `target_repos`).
// Only valid canonical repository URLs are accepted; prose is never scraped heuristically.
func ExtractTargetRepos(head string) []string {
	text := strings.TrimPrefix(strings.ReplaceAll(head, "\r\n", "\n"), "\uFEFF")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}

	endIdx := -1
	for i := 1; i < len(lines) && i <= 60; i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx < 0 {
		return nil
	}

	seen := make(map[string]struct{})
	var repos []string
	add := func(raw string) {
		if canonical, ok := CanonicalRepoURL(raw); ok {
			if _, dup := seen[canonical]; !dup {
				seen[canonical] = struct{}{}
				repos = append(repos, canonical)
			}
		}
	}

	inList := false
	for i := 1; i < endIdx; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if inList {
			if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-\t") {
				add(strings.TrimSpace(trimmed[1:]))
				continue
			}
			inList = false
		}
		colonIdx := strings.IndexByte(trimmed, ':')
		if colonIdx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:colonIdx]))
		switch key {
		case "repo", "repos", "repository", "repositories", "target_repo", "target_repos", "targetrepo", "targetrepos":
			val := strings.TrimSpace(trimmed[colonIdx+1:])
			if val == "" {
				inList = true
				continue
			}
			if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
				inner := strings.TrimSuffix(strings.TrimPrefix(val, "["), "]")
				for _, part := range strings.Split(inner, ",") {
					add(part)
				}
			} else {
				add(val)
			}
		}
	}

	sort.Strings(repos)
	return repos
}
