package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
)

// Path returns the absolute path to .syspec.json in the repository root.
func Path(repoTopLevel string) string {
	return filepath.Join(repoTopLevel, ConfigFileName)
}

// Load reads and validates .syspec.json from repoTopLevel.
// Distinguishes CONFIG_NOT_FOUND, CONFIG_CORRUPTED (including Git merge conflict markers),
// and UNSUPPORTED_SCHEMA_VERSION.
func Load(repoTopLevel string) (*Config, error) {
	p := Path(repoTopLevel)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errs.New(errs.ErrConfigNotFound, ".syspec.json not found; run 'git syspec init' first").
				WithDetails(map[string]any{"path": p})
		}
		return nil, errs.Wrap(errs.ErrInternal, "cannot read .syspec.json", err)
	}

	if hasConflictMarkers(raw) {
		return nil, errs.New(errs.ErrConfigCorrupted, ".syspec.json contains unresolved Git merge conflict markers; resolve conflicts or run 'git syspec init --repair'").
			WithDetails(map[string]any{"path": p, "hasConflictMarkers": true})
	}

	// Probe schemaVersion before full unmarshaling to guarantee clean version errors.
	var probe struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, errs.Wrap(errs.ErrConfigCorrupted, ".syspec.json is not valid JSON; run 'git syspec init --repair'", err).
			WithDetails(map[string]any{"path": p, "hasConflictMarkers": false})
	}
	if probe.SchemaVersion <= 0 {
		return nil, errs.New(errs.ErrConfigCorrupted, ".syspec.json is missing a valid schemaVersion").
			WithDetails(map[string]any{"path": p})
	}
	if probe.SchemaVersion > CurrentSchemaVersion {
		return nil, errs.New(errs.ErrUnsupportedSchemaVersion, ".syspec.json uses a newer schemaVersion than supported by this binary").
			WithDetails(map[string]any{
				"foundSchemaVersion":     probe.SchemaVersion,
				"supportedSchemaVersion": CurrentSchemaVersion,
			})
	}

	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, errs.Wrap(errs.ErrConfigCorrupted, "failed decoding .syspec.json", err).
			WithDetails(map[string]any{"path": p})
	}

	if cfg.Specs.Mode != ModeRemote && cfg.Specs.Mode != ModeEmbedded {
		return nil, errs.New(errs.ErrConfigCorrupted, "invalid specs.mode in .syspec.json: "+cfg.Specs.Mode)
	}
	cfg.Normalize()
	return &cfg, nil
}

// Save deterministically normalizes and atomically writes .syspec.json.
func Save(repoTopLevel string, cfg *Config) error {
	cfg.Normalize()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return errs.Wrap(errs.ErrInternal, "failed serializing .syspec.json", err)
	}
	data = append(data, '\n')
	if err := lock.WriteFileAtomic(Path(repoTopLevel), data, 0644); err != nil {
		return errs.Wrap(errs.ErrInternal, "failed writing .syspec.json atomically", err)
	}
	return nil
}

func hasConflictMarkers(data []byte) bool {
	return bytes.Contains(data, []byte("<<<<<<<")) &&
		bytes.Contains(data, []byte("=======")) &&
		bytes.Contains(data, []byte(">>>>>>>"))
}
