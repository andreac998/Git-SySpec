package specs

import (
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
)

// IndexedSpec represents a single canonically hashed specification unit (file or directory).
type IndexedSpec struct {
	SpecPath     string   `json:"specPath"`
	Kind         string   `json:"kind"` // "file" or "directory"
	SpecSHA256   string   `json:"specSha256"`
	IsBinary     bool     `json:"isBinary,omitempty"`
	IsLFSPointer bool     `json:"lfsPointer,omitempty"`
	LFSOID       string   `json:"lfsOid,omitempty"`
	FileCount    int      `json:"fileCount,omitempty"`
	TargetRepos  []string `json:"targetRepos,omitempty"`
}

// ToCandidate converts an IndexedSpec to a config.SpecCandidate for --spec lookup.
func (s IndexedSpec) ToCandidate() config.SpecCandidate {
	return config.SpecCandidate{
		SpecPath:   s.SpecPath,
		SpecSHA256: s.SpecSHA256,
		Kind:       s.Kind,
		LFSPointer: s.IsLFSPointer,
	}
}

// IndexResult bundles indexed specs with provider diagnostics and upstream status.
type IndexResult struct {
	Specs                []IndexedSpec
	Warnings             []errs.Warning
	SpecsDirty           *gitx.DirtyState
	ResolvedCommit       string
	UpdateAvailable      bool
	UpstreamLatest       string
	RefDiverged          bool
	SparseCheckoutActive bool
	SpecsRepoDir         string // Bare cache dir (remote) or <specsDir> (embedded)
	CaseMismatches       map[string]string // registeredPath -> actualPathOnDisk
	SparseHiddenPaths    map[string]bool   // mapped paths absent on disk due to sparse-checkout
}

// FetchResult describes the result of fetching upstream remote specs.
type FetchResult struct {
	Fetched         bool
	UpdateAvailable bool
	UpstreamLatest  string
	RefDiverged     bool
	Warnings        []errs.Warning
}
