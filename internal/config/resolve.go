package config

import (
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

// ResolveSpec uniquely resolves a user-supplied --spec value (either specPath or specSha256/prefix).
// Priority: exact normalized specPath -> exact specSha256 -> unique hex prefix (>=7 chars).
// Returns AMBIGUOUS_SPEC if multiple candidates match, or SPEC_NOT_FOUND if none match.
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
		paths := make([]string, len(exactSHA))
		for i, c := range exactSHA {
			paths[i] = c.SpecPath
		}
		return SpecCandidate{}, errs.New(errs.ErrAmbiguousSpec, "multiple specs share the same SHA-256; specify exact specPath").
			WithDetails(map[string]any{"query": rawQuery, "matches": paths})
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
			paths := make([]string, len(prefixMatches))
			for i, c := range prefixMatches {
				paths[i] = c.SpecPath
			}
			return SpecCandidate{}, errs.New(errs.ErrAmbiguousSpec, "SHA-256 prefix matches multiple specs; provide a longer prefix or exact specPath").
				WithDetails(map[string]any{"query": rawQuery, "matches": paths})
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
