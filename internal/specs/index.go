package specs

import (
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// rawFileEntry is a normalized blob/file entry ready to be grouped into single-file
// or multi-file/directory spec units.
type rawFileEntry struct {
	Path        string // NFC POSIX relative to specs repo root
	HashResult  canon.HashResult
	TargetRepos []string
}

// buildIndexedSpecs groups hashed file entries into canonical spec units according to
// specRoots and filter rules:
//   - If specRoots is empty: every file passing filters becomes an individual "file" spec.
//   - If a specRoot contains glob wildcards ('*' or '?'): every matching file passing filters
//     becomes an individual "file" spec (auto-discovery without changing filterFingerprint).
//   - If a specRoot ends with '/' or matches a directory prefix (and is not an exact file):
//     all files under that directory passing filters are combined into one "directory" spec
//     using canonical multi-file framing `<relPath_NFC_POSIX>\0<fileSha256>\n`.
//   - If a specRoot matches an exact file path: that file becomes a "file" spec.
func buildIndexedSpecs(entries []rawFileEntry, specRoots []string, filters canon.FilterRules) []IndexedSpec {
	byPath := make(map[string]rawFileEntry, len(entries))
	for _, e := range entries {
		e.Path = norm.NFC.String(strings.ReplaceAll(e.Path, "\\", "/"))
		byPath[e.Path] = e
	}

	if len(specRoots) == 0 {
		out := make([]IndexedSpec, 0, len(entries))
		for _, e := range entries {
			if !filters.Matches(e.Path) {
				continue
			}
			out = append(out, IndexedSpec{
				SpecPath:     e.Path,
				Kind:         config.SpecKindFile,
				SpecSHA256:   e.HashResult.SHA256,
				IsBinary:     e.HashResult.IsBinary,
				IsLFSPointer: e.HashResult.IsLFSPointer,
				LFSOID:       e.HashResult.LFSOID,
				FileCount:    1,
				TargetRepos:  e.TargetRepos,
			})
		}
		sortSpecs(out)
		return out
	}

	seen := make(map[string]struct{})
	var out []IndexedSpec

	for _, rawRoot := range specRoots {
		cleanRoot := norm.NFC.String(strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(rawRoot), "\\", "/"), "./"))
		if cleanRoot == "" || cleanRoot == "." {
			// Whole repo treated as individual specs
			for _, e := range entries {
				if !filters.Matches(e.Path) {
					continue
				}
				if _, dup := seen[e.Path]; dup {
					continue
				}
				seen[e.Path] = struct{}{}
				out = append(out, IndexedSpec{
					SpecPath:     e.Path,
					Kind:         config.SpecKindFile,
					SpecSHA256:   e.HashResult.SHA256,
					IsBinary:     e.HashResult.IsBinary,
					IsLFSPointer: e.HashResult.IsLFSPointer,
					LFSOID:       e.HashResult.LFSOID,
					FileCount:    1,
					TargetRepos:  e.TargetRepos,
				})
			}
			continue
		}

		// Glob pattern expands each matching file passing filters into an individual "file" spec
		if security.IsGlobPattern(cleanRoot) {
			for _, e := range entries {
				if !canon.MatchGlob(cleanRoot, e.Path) || !filters.Matches(e.Path) {
					continue
				}
				if _, dup := seen[e.Path]; dup {
					continue
				}
				seen[e.Path] = struct{}{}
				out = append(out, IndexedSpec{
					SpecPath:     e.Path,
					Kind:         config.SpecKindFile,
					SpecSHA256:   e.HashResult.SHA256,
					IsBinary:     e.HashResult.IsBinary,
					IsLFSPointer: e.HashResult.IsLFSPointer,
					LFSOID:       e.HashResult.LFSOID,
					FileCount:    1,
					TargetRepos:  e.TargetRepos,
				})
			}
			continue
		}

		explicitDir := strings.HasSuffix(cleanRoot, "/")
		trimmed := strings.TrimSuffix(cleanRoot, "/")

		// Exact file match (only if not explicitly requested as directory with trailing '/')
		if !explicitDir {
			if e, ok := byPath[trimmed]; ok {
				if _, dup := seen[trimmed]; !dup {
					seen[trimmed] = struct{}{}
					out = append(out, IndexedSpec{
						SpecPath:     trimmed,
						Kind:         config.SpecKindFile,
						SpecSHA256:   e.HashResult.SHA256,
						IsBinary:     e.HashResult.IsBinary,
						IsLFSPointer: e.HashResult.IsLFSPointer,
						LFSOID:       e.HashResult.LFSOID,
						FileCount:    1,
						TargetRepos:  e.TargetRepos,
					})
				}
				continue
			}
		}

		// Directory / multi-file spec unit
		prefix := trimmed + "/"
		var framed []canon.FramedFile
		hasLFS := false
		dirRepoSet := make(map[string]struct{})
		var dirRepos []string
		for _, e := range entries {
			if !strings.HasPrefix(e.Path, prefix) {
				continue
			}
			rel := strings.TrimPrefix(e.Path, prefix)
			if !filters.Matches(rel) && !filters.Matches(e.Path) {
				continue
			}
			// Re-check exclusions on both relative and full path so exclusions always win
			if !filters.Matches(e.Path) {
				continue
			}
			framed = append(framed, canon.FramedFile{
				RelPath:    rel,
				FileSHA256: e.HashResult.SHA256,
			})
			if e.HashResult.IsLFSPointer {
				hasLFS = true
			}
			for _, r := range e.TargetRepos {
				if _, dup := dirRepoSet[r]; !dup {
					dirRepoSet[r] = struct{}{}
					dirRepos = append(dirRepos, r)
				}
			}
		}
		sort.Strings(dirRepos)

		if len(framed) > 0 {
			specKey := trimmed
			if explicitDir {
				specKey = trimmed + "/"
			}
			if _, dup := seen[specKey]; !dup {
				seen[specKey] = struct{}{}
				out = append(out, IndexedSpec{
					SpecPath:     specKey,
					Kind:         config.SpecKindDir,
					SpecSHA256:   canon.HashMultiFile(framed),
					IsLFSPointer: hasLFS,
					FileCount:    len(framed),
					TargetRepos:  dirRepos,
				})
			}
		}
	}

	sortSpecs(out)
	return out
}

func sortSpecs(list []IndexedSpec) {
	sort.Slice(list, func(i, j int) bool {
		return list[i].SpecPath < list[j].SpecPath
	})
}
