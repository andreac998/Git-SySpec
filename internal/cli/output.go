package cli

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

// Version is the semantic version of git-syspec (overridable via -ldflags at build time).
var Version = "0.10.0"

// Envelope is the strict JSON output contract written exclusively to stdout when --json is set.
type Envelope struct {
	SchemaVersion int            `json:"schemaVersion"`
	Version       string         `json:"version"`
	Command       string         `json:"command"`
	OK            bool           `json:"ok"`
	ExitCode      int            `json:"exitCode"`
	Warnings      []errs.Warning `json:"warnings,omitempty"`
	Error         *errs.Error    `json:"error,omitempty"`
	Data          any            `json:"data,omitempty"`
}

// WriteResponse writes the command outcome to stdout (strictly JSON when jsonMode is true)
// and any diagnostic text to stderr when jsonMode is false.
func WriteResponse(stdout, stderr io.Writer, jsonMode bool, env Envelope) int {
	if env.SchemaVersion == 0 {
		env.SchemaVersion = config.CurrentSchemaVersion
	}
	if env.Version == "" {
		env.Version = Version
	}

	if jsonMode {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		_ = enc.Encode(env)
		return env.ExitCode
	}

	return renderHuman(stdout, stderr, env)
}

// HasJSONFlag scans raw CLI args before "--" so even argument parsing errors emit valid JSON.
// Recognizes both `--json` and `--format json` / `--format=json`.
func HasJSONFlag(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if a == "--json" || a == "--json=true" {
			return true
		}
		if strings.EqualFold(a, "--format=json") {
			return true
		}
		if a == "--format" && i+1 < len(args) && strings.EqualFold(strings.TrimSpace(args[i+1]), "json") {
			return true
		}
	}
	return false
}

// SplitCommaOrRepeat splits comma-separated flag values while supporting repeated flags.
func SplitCommaOrRepeat(values []string) []string {
	var out []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}
