package canon

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"
)

const (
	SymlinkPolicyExclude    = "exclude"
	SymlinkPolicyHashTarget = "hash-target"
)

// FilterRules defines include/exclude globs and symlink handling for spec indexing.
type FilterRules struct {
	Include       []string `json:"include"`
	Exclude       []string `json:"exclude"`
	SymlinkPolicy string   `json:"symlinkPolicy"`
}

// DefaultFilterRules returns safe cross-OS defaults excluding VCS and temp artifacts.
func DefaultFilterRules() FilterRules {
	return FilterRules{
		Include: []string{"**/*"},
		Exclude: []string{
			".git/**",
			"**/.git/**",
			"**/.DS_Store",
			"**/Thumbs.db",
			"**/*.tmp",
			"**/*.swp",
			"**/*~",
		},
		SymlinkPolicy: SymlinkPolicyExclude,
	}
}

// Normalized returns a deterministically sorted, deduplicated copy of FilterRules.
func (f FilterRules) Normalized() FilterRules {
	out := FilterRules{
		Include:       dedupeSortedGlobs(f.Include),
		Exclude:       dedupeSortedGlobs(f.Exclude),
		SymlinkPolicy: strings.ToLower(strings.TrimSpace(f.SymlinkPolicy)),
	}
	if len(out.Include) == 0 {
		out.Include = []string{"**/*"}
	}
	if out.SymlinkPolicy == "" {
		out.SymlinkPolicy = SymlinkPolicyExclude
	}
	return out
}

// Fingerprint computes a deterministic SHA-256 fingerprint of the filter rules
// so local filter changes can be distinguished as FILTER_CHANGED.
func (f FilterRules) Fingerprint() string {
	n := f.Normalized()
	h := sha256.New()
	for _, inc := range n.Include {
		_, _ = h.Write([]byte("include\x00" + inc + "\n"))
	}
	for _, exc := range n.Exclude {
		_, _ = h.Write([]byte("exclude\x00" + exc + "\n"))
	}
	_, _ = h.Write([]byte("symlink\x00" + n.SymlinkPolicy + "\n"))
	return hex.EncodeToString(h.Sum(nil))
}

// Matches reports whether relPosixPath is included and not excluded by the filter rules.
func (f FilterRules) Matches(relPosixPath string) bool {
	p := strings.TrimPrefix(strings.ReplaceAll(relPosixPath, "\\", "/"), "./")
	n := f.Normalized()
	included := false
	for _, pat := range n.Include {
		if MatchGlob(pat, p) {
			included = true
			break
		}
	}
	if !included {
		return false
	}
	for _, pat := range n.Exclude {
		if MatchGlob(pat, p) {
			return false
		}
	}
	return true
}

// MatchesAny reports whether posixPath matches at least one pattern in globs.
func MatchesAny(globs []string, posixPath string) bool {
	p := strings.TrimPrefix(strings.ReplaceAll(posixPath, "\\", "/"), "./")
	for _, g := range globs {
		if MatchGlob(g, p) {
			return true
		}
	}
	return false
}

// MatchesSharedRules evaluates sharedFiles patterns supporting negation (`!pattern`).
// A path is considered shared if it matches at least one positive pattern and does NOT
// match any negation pattern (`!pattern`). Evaluation is deterministic and order-independent.
func MatchesSharedRules(patterns []string, posixPath string) bool {
	p := strings.TrimPrefix(strings.ReplaceAll(posixPath, "\\", "/"), "./")
	matchedPositive := false
	for _, raw := range patterns {
		pat := strings.TrimSpace(raw)
		if pat == "" || strings.HasPrefix(pat, "!") {
			continue
		}
		if MatchGlob(pat, p) {
			matchedPositive = true
			break
		}
	}
	if !matchedPositive {
		return false
	}
	for _, raw := range patterns {
		pat := strings.TrimSpace(raw)
		if !strings.HasPrefix(pat, "!") {
			continue
		}
		neg := strings.TrimSpace(strings.TrimPrefix(pat, "!"))
		if neg != "" && MatchGlob(neg, p) {
			return false
		}
	}
	return true
}

// MatchGlob matches a POSIX path against a glob supporting '*', '?', and '**'.
func MatchGlob(pattern, target string) bool {
	pattern = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(pattern), "\\", "/"), "./")
	target = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(target), "\\", "/"), "./")
	if pattern == "" {
		return false
	}
	if pattern == "**" || pattern == "**/*" {
		return true
	}
	patSegs := strings.Split(pattern, "/")
	tgtSegs := strings.Split(target, "/")
	return matchSegments(patSegs, tgtSegs)
}

func matchSegments(pat, tgt []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			// Collapse consecutive **
			for len(pat) > 1 && pat[1] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 1 {
				return true
			}
			for i := 0; i <= len(tgt); i++ {
				if matchSegments(pat[1:], tgt[i:]) {
					return true
				}
			}
			return false
		}
		if len(tgt) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], tgt[0])
		if err != nil || !ok {
			return false
		}
		pat = pat[1:]
		tgt = tgt[1:]
	}
	return len(tgt) == 0
}

func dedupeSortedGlobs(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, g := range in {
		clean := strings.ReplaceAll(strings.TrimSpace(g), "\\", "/")
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; !ok {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	sort.Strings(out)
	return out
}
