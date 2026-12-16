package config

import (
	"path"
	"sort"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// SpecCandidate represents an indexed or configured specification available for resolution.
type SpecCandidate struct {
	SpecPath   string
	SpecSHA256 string
	Kind       string
	LFSPointer bool
}

// ResolveSpec uniquely resolves a user-supplied spec query (exact path, SHA-256/prefix,
// directory-aligned path suffix, or unique basename/stem).
// Priority: exact normalized specPath -> exact specSha256 -> unique hex prefix (>=7 chars)
// -> unique directory-aligned suffix -> unique stem without extension.
// Strictly fail-closed: returns AMBIGUOUS_SPEC if multiple candidates match, or SPEC_NOT_FOUND if none match.
func ResolveSpec(candidates []SpecCandidate, rawQuery, root string) (SpecCandidate, error) {
	if err := security.ValidateSpecArg(rawQuery); err != nil {
		return SpecCandidate{}, err
	}

	// 1. Exact normalized specPath match (handling optional trailing '/' on directory specs).
	normPath, pathErr := security.NormalizeSpecPath(root, rawQuery)
	if pathErr == nil {
		for _, c := range candidates {
			if c.SpecPath == normPath || strings.TrimSuffix(c.SpecPath, "/") == normPath {
				return c, nil
			}
		}
	}

	// 2. Exact SHA-256 match (case-insensitive)
	qLower := strings.ToLower(strings.TrimSpace(rawQuery))
	var exactSHA []SpecCandidate
	for _, c := range candidates {
		if strings.ToLower(c.SpecSHA256) == qLower {
			exactSHA = append(exactSHA, c)
		}
	}
	if len(exactSHA) == 1 {
		return exactSHA[0], nil
	}
	if len(exactSHA) > 1 {
		return SpecCandidate{}, ambiguousSpecError(rawQuery, exactSHA, "multiple specs share the same SHA-256; specify exact specPath")
	}

	// 3. Prefix SHA-256 match (>= 7 hex chars)
	if security.IsHexSHA(qLower) {
		var prefixMatches []SpecCandidate
		for _, c := range candidates {
			if strings.HasPrefix(strings.ToLower(c.SpecSHA256), qLower) {
				prefixMatches = append(prefixMatches, c)
			}
		}
		if len(prefixMatches) == 1 {
			return prefixMatches[0], nil
		}
		if len(prefixMatches) > 1 {
			return SpecCandidate{}, ambiguousSpecError(rawQuery, prefixMatches, "SHA-256 prefix matches multiple specs; provide a longer prefix or exact specPath")
		}
	}

	// 4. Unique directory-aligned path suffix match (e.g. "auth/oauth2.md" or "oauth2.md" -> "specs/auth/oauth2.md").
	if pathErr == nil && normPath != "" {
		suffix := "/" + normPath
		var suffixMatches []SpecCandidate
		for _, c := range candidates {
			trimmed := strings.TrimSuffix(c.SpecPath, "/")
			if strings.HasSuffix(trimmed, suffix) {
				suffixMatches = append(suffixMatches, c)
			}
		}
		if len(suffixMatches) == 1 {
			return suffixMatches[0], nil
		}
		if len(suffixMatches) > 1 {
			return SpecCandidate{}, ambiguousSpecError(rawQuery, suffixMatches, "'"+rawQuery+"' matches multiple specs; specify a more specific path")
		}

		// 5. Unique filename stem match without extension (only when query has no '/').
		if !strings.Contains(normPath, "/") {
			var stemMatches []SpecCandidate
			for _, c := range candidates {
				trimmed := strings.TrimSuffix(c.SpecPath, "/")
				base := path.Base(trimmed)
				ext := path.Ext(base)
				if ext == "" {
					continue
				}
				stem := strings.TrimSuffix(base, ext)
				if stem != "" && stem == normPath {
					stemMatches = append(stemMatches, c)
				}
			}
			if len(stemMatches) == 1 {
				return stemMatches[0], nil
			}
			if len(stemMatches) > 1 {
				return SpecCandidate{}, ambiguousSpecError(rawQuery, stemMatches, "'"+rawQuery+"' matches multiple specs; specify a more specific path")
			}
		}
	}

	// If path looked out of bounds and did not match any SHA, return PATH_OUT_OF_BOUNDS.
	if pathErr != nil {
		if ae, ok := errs.As(pathErr); ok && ae.Code == errs.ErrPathOutOfBounds {
			return SpecCandidate{}, pathErr
		}
	}

	return SpecCandidate{}, errs.New(errs.ErrSpecNotFound, "specification not found: "+rawQuery).
		WithDetails(map[string]any{"query": rawQuery})
}

func ambiguousSpecError(rawQuery string, matches []SpecCandidate, msg string) error {
	paths := make([]string, len(matches))
	for i, c := range matches {
		paths[i] = c.SpecPath
	}
	sort.Strings(paths)
	return errs.New(errs.ErrAmbiguousSpec, msg+": "+strings.Join(paths, ", ")).
		WithDetails(map[string]any{"query": rawQuery, "matches": paths})
}
