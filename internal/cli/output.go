package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

// Version is the semantic version of git-syspec (overridable via -ldflags at build time).
var Version = "0.1.1"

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

	// Compact human-readable output (extended rich formatting is planned in v0.2.0)
	for _, w := range env.Warnings {
		fmt.Fprintf(stderr, "warning [%s]: %s\n", w.Code, w.Message)
	}
	if env.Error != nil {
		fmt.Fprintf(stderr, "error [%s]: %s\n", env.Error.Code, env.Error.Message)
		return env.ExitCode
	}
	if env.Data != nil {
		raw, err := json.MarshalIndent(env.Data, "", "  ")
		if err == nil {
			fmt.Fprintln(stdout, string(raw))
		}
	} else {
		fmt.Fprintf(stdout, "git-syspec %s: ok\n", env.Command)
	}
	return env.ExitCode
}

// HasJSONFlag scans raw CLI args before "--" so even argument parsing errors emit valid JSON.
func HasJSONFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--json" || a == "--json=true" {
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
