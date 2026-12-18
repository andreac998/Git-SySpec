package config

import (
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/canon"
)

const (
	// CurrentSchemaVersion is the highest .syspec.json schema supported by this binary.
	CurrentSchemaVersion = 1
	// DefaultSchemaURL is the canonical JSON Schema URL written to freshly initialized .syspec.json files.
	DefaultSchemaURL = "https://raw.githubusercontent.com/andreac998/Git-SySpec/main/schemas/syspec.v1.schema.json"
	// DefaultHistoryLimit bounds compact history per mapping.
	DefaultHistoryLimit = 20
	// ConfigFileName is the repository-local sync state file.
	ConfigFileName = ".syspec.json"

	ModeRemote   = "remote"
	ModeEmbedded = "embedded"

	SpecKindFile = "file"
	SpecKindDir  = "directory"

	MappingStatusBuilding = "building"

	RepoScopeAll      = "all"
	RepoScopeThisRepo = "this-repo"
)

// Config represents the persisted `.syspec.json` file in the code repository.
type Config struct {
	Schema        string      `json:"$schema,omitempty"`
	SchemaVersion int         `json:"schemaVersion"`
	BaseBranch    string      `json:"baseBranch,omitempty"`
	RepoScope     string      `json:"repoScope,omitempty"`
	AgentFile     string      `json:"agentFile,omitempty"`
	AgentFiles    []string    `json:"agentFiles,omitempty"`
	Specs         SpecsConfig `json:"specs"`
	SharedFiles   []string    `json:"sharedFiles,omitempty"`
	HistoryLimit  int         `json:"historyLimit"`
	Mappings      []Mapping   `json:"mappings"`
}

// SpecsConfig holds specs-repo connection and indexing settings.
type SpecsConfig struct {
	Mode              string            `json:"mode"`
	URL               string            `json:"url,omitempty"`
	EmbeddedDir       string            `json:"embeddedDir,omitempty"`
	PinnedRef         string            `json:"pinnedRef,omitempty"`
	ResolvedCommit    string            `json:"resolvedCommit,omitempty"`
	SpecRoots         []string          `json:"specRoots,omitempty"`
	Filters           canon.FilterRules `json:"filters"`
	FilterFingerprint string            `json:"filterFingerprint"`
}

// BuildingInfo tracks collaborative in-progress work on a specification.
type BuildingInfo struct {
	Assignee         string `json:"assignee,omitempty"`
	Branch           string `json:"branch,omitempty"`
	StartedAt        string `json:"startedAt"`
	TargetSpecSHA256 string `json:"targetSpecSha256,omitempty"`
	Note             string `json:"note,omitempty"`
}

// Mapping binds a canonical spec (specPath + specSha256) to a code repository commitSha.
type Mapping struct {
	SpecPath          string         `json:"specPath"`
	Kind              string         `json:"kind"`
	SpecSHA256        string         `json:"specSha256"`
	SpecCommitSHA     string         `json:"specCommitSha,omitempty"`
	FilterFingerprint string         `json:"filterFingerprint,omitempty"`
	CommitSHA         string         `json:"commitSha,omitempty"`
	Branch            string         `json:"branch,omitempty"`
	MarkedAt          string         `json:"markedAt,omitempty"`
	Status            string         `json:"status,omitempty"`
	Building          *BuildingInfo  `json:"building,omitempty"`
	Files             []string       `json:"files,omitempty"`
	WatchedFiles      []string       `json:"watchedFiles,omitempty"`
	SharedFiles       []string       `json:"sharedFiles,omitempty"`
	LFSPointer        bool           `json:"lfsPointer,omitempty"`
	History           []HistoryEntry `json:"history,omitempty"`
}

// HistoryEntry records a historical specSha256 <-> commitSha completion in UTC ISO-8601.
type HistoryEntry struct {
	SpecSHA256    string `json:"specSha256"`
	SpecCommitSHA string `json:"specCommitSha,omitempty"`
	CommitSHA     string `json:"commitSha"`
	Branch        string `json:"branch,omitempty"`
	MarkedAt      string `json:"markedAt"`
}

// Normalize sorts all keys, paths, mappings, and history entries deterministically
// to minimize Git merge conflicts across parallel branches.
func (c *Config) Normalize() {
	if c.SchemaVersion == 0 {
		c.SchemaVersion = CurrentSchemaVersion
	}
	if c.HistoryLimit <= 0 {
		c.HistoryLimit = DefaultHistoryLimit
	}
	c.BaseBranch = strings.TrimSpace(c.BaseBranch)
	c.RepoScope = strings.ToLower(strings.TrimSpace(c.RepoScope))
	c.AgentFile = norm.NFC.String(strings.ReplaceAll(strings.TrimSpace(c.AgentFile), "\\", "/"))
	c.AgentFiles = dedupeSortedNFC(c.AgentFiles)
	c.Specs.Filters = c.Specs.Filters.Normalized()
	c.Specs.FilterFingerprint = c.Specs.Filters.Fingerprint()

	c.Specs.SpecRoots = dedupeSortedNFC(c.Specs.SpecRoots)
	c.SharedFiles = dedupeSortedNFC(c.SharedFiles)

	if c.Mappings == nil {
		c.Mappings = []Mapping{}
	}
	for i := range c.Mappings {
		m := &c.Mappings[i]
		m.SpecPath = norm.NFC.String(strings.ReplaceAll(m.SpecPath, "\\", "/"))
		if m.Kind == "" {
			m.Kind = SpecKindFile
		}
		m.Status = strings.ToLower(strings.TrimSpace(m.Status))
		m.Branch = norm.NFC.String(strings.TrimSpace(m.Branch))
		if m.Building != nil {
			m.Building.Assignee = norm.NFC.String(strings.TrimSpace(m.Building.Assignee))
			m.Building.Branch = norm.NFC.String(strings.TrimSpace(m.Building.Branch))
			m.Building.StartedAt = strings.TrimSpace(m.Building.StartedAt)
			m.Building.TargetSpecSHA256 = strings.TrimSpace(m.Building.TargetSpecSHA256)
			m.Building.Note = norm.NFC.String(strings.TrimSpace(m.Building.Note))
		}
		m.Files = dedupeSortedNFC(m.Files)
		m.WatchedFiles = dedupeSortedNFC(m.WatchedFiles)
		m.SharedFiles = dedupeSortedNFC(m.SharedFiles)
		for j := range m.History {
			m.History[j].Branch = norm.NFC.String(strings.TrimSpace(m.History[j].Branch))
		}
		// Sort history descending by MarkedAt (UTC ISO-8601), deterministic tie-break by CommitSHA, SpecSHA256
		sort.Slice(m.History, func(a, b int) bool {
			if m.History[a].MarkedAt != m.History[b].MarkedAt {
				return m.History[a].MarkedAt > m.History[b].MarkedAt
			}
			if m.History[a].CommitSHA != m.History[b].CommitSHA {
				return m.History[a].CommitSHA < m.History[b].CommitSHA
			}
			return m.History[a].SpecSHA256 < m.History[b].SpecSHA256
		})
		if len(m.History) > c.HistoryLimit {
			m.History = m.History[:c.HistoryLimit]
		}
	}

	sort.Slice(c.Mappings, func(i, j int) bool {
		if c.Mappings[i].SpecPath != c.Mappings[j].SpecPath {
			return c.Mappings[i].SpecPath < c.Mappings[j].SpecPath
		}
		return c.Mappings[i].CommitSHA < c.Mappings[j].CommitSHA
	})
}

// FindMappingByPath returns a pointer to the mapping matching normalized specPath, or nil.
func (c *Config) FindMappingByPath(specPath string) *Mapping {
	target := norm.NFC.String(strings.ReplaceAll(specPath, "\\", "/"))
	for i := range c.Mappings {
		if c.Mappings[i].SpecPath == target {
			return &c.Mappings[i]
		}
	}
	return nil
}

// UpsertMapping updates an existing mapping for specPath or inserts a new one.
func (c *Config) UpsertMapping(m Mapping) {
	m.SpecPath = norm.NFC.String(strings.ReplaceAll(m.SpecPath, "\\", "/"))
	for i := range c.Mappings {
		if c.Mappings[i].SpecPath == m.SpecPath {
			c.Mappings[i] = m
			return
		}
	}
	c.Mappings = append(c.Mappings, m)
}

// RemoveMappingByPath removes the mapping matching normalized specPath, returning true if removed.
func (c *Config) RemoveMappingByPath(specPath string) bool {
	target := norm.NFC.String(strings.ReplaceAll(specPath, "\\", "/"))
	for i := range c.Mappings {
		if c.Mappings[i].SpecPath == target {
			c.Mappings = append(c.Mappings[:i], c.Mappings[i+1:]...)
			return true
		}
	}
	return false
}

func dedupeSortedNFC(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, it := range items {
		s := norm.NFC.String(strings.ReplaceAll(strings.TrimSpace(it), "\\", "/"))
		if s == "" {
			continue
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
