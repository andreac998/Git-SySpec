package drift

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/agentmd"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

// DoctorOptions configures `git syspec doctor`.
type DoctorOptions struct {
	Network bool
}

// DoctorCheck represents a single diagnostic check outcome.
type DoctorCheck struct {
	Name        string         `json:"name"`
	Status      string         `json:"status"` // "ok", "warn", "fail"
	Message     string         `json:"message"`
	Remediation string         `json:"remediation,omitempty"`
	Details     map[string]any `json:"details,omitempty"`
}

// DoctorReport is the structured output of `git syspec doctor`.
type DoctorReport struct {
	Healthy bool          `json:"healthy"`
	Checks  []DoctorCheck `json:"checks"`
}

// RunDoctor executes deterministic non-destructive environment and repository health checks.
func RunDoctor(ctx context.Context, runner *gitx.Runner, workDir string, opts DoctorOptions) *DoctorReport {
	rep := &DoctorReport{Healthy: true, Checks: make([]DoctorCheck, 0, 8)}

	addCheck := func(c DoctorCheck) {
		if c.Status == "fail" {
			rep.Healthy = false
		}
		rep.Checks = append(rep.Checks, c)
	}

	// 1. git_version (>= 2.20)
	rawVer, maj, min, verErr := runner.GitVersion(ctx)
	if verErr != nil {
		addCheck(DoctorCheck{
			Name:        "git_version",
			Status:      "fail",
			Message:     "git executable not found or failed to run",
			Remediation: "Install Git >= 2.20 and ensure it is available on PATH.",
		})
	} else if maj < 2 || (maj == 2 && min < 20) {
		addCheck(DoctorCheck{
			Name:        "git_version",
			Status:      "fail",
			Message:     fmt.Sprintf("%s (requires Git >= 2.20)", rawVer),
			Remediation: "Upgrade Git to version 2.20 or newer.",
			Details:     map[string]any{"version": rawVer, "major": maj, "minor": min},
		})
	} else {
		addCheck(DoctorCheck{
			Name:    "git_version",
			Status:  "ok",
			Message: rawVer,
			Details: map[string]any{"version": rawVer, "major": maj, "minor": min},
		})
	}

	// 2. path_registration (git-syspec on PATH)
	if binPath, lpErr := exec.LookPath("git-syspec"); lpErr == nil {
		addCheck(DoctorCheck{
			Name:    "path_registration",
			Status:  "ok",
			Message: "git-syspec found in PATH: " + binPath,
			Details: map[string]any{"path": binPath},
		})
	} else {
		addCheck(DoctorCheck{
			Name:        "path_registration",
			Status:      "warn",
			Message:     "git-syspec executable not found in PATH",
			Remediation: "Install git-syspec into a directory on PATH (e.g. `go install ./cmd/git-syspec`) so `git syspec` works as a native Git subcommand.",
		})
	}

	// 3. repo_context
	codeCtx, ctxErr := runner.ResolveRepoContext(ctx, workDir)
	if ctxErr != nil {
		addCheck(DoctorCheck{
			Name:        "repo_context",
			Status:      "fail",
			Message:     "not inside a Git repository",
			Remediation: "Run `git init` or change directory into a Git working tree.",
		})
		// Still report pr_cli before returning
		addCheck(checkPRCLI())
		return rep
	}
	var ctxNotes []string
	ctxStatus := "ok"
	if codeCtx.UnbornHead {
		ctxStatus = "warn"
		ctxNotes = append(ctxNotes, "unborn HEAD (no commits yet)")
	}
	if codeCtx.DetachedHead {
		ctxStatus = "warn"
		ctxNotes = append(ctxNotes, "detached HEAD")
	}
	if codeCtx.IsShallow {
		ctxStatus = "warn"
		ctxNotes = append(ctxNotes, "shallow clone (use fetch-depth: 0 in CI)")
	}
	if codeCtx.SparseCheckout {
		ctxStatus = "warn"
		ctxNotes = append(ctxNotes, "sparse-checkout active")
	}
	ctxMsg := "valid Git repository (" + codeCtx.TopLevel + ")"
	if len(ctxNotes) > 0 {
		ctxMsg += " [" + strings.Join(ctxNotes, "; ") + "]"
	}
	addCheck(DoctorCheck{
		Name:    "repo_context",
		Status:  ctxStatus,
		Message: ctxMsg,
		Details: map[string]any{
			"topLevel":       codeCtx.TopLevel,
			"unbornHead":     codeCtx.UnbornHead,
			"detachedHead":   codeCtx.DetachedHead,
			"isShallow":      codeCtx.IsShallow,
			"sparseCheckout": codeCtx.SparseCheckout,
		},
	})

	// 4. config_valid (.syspec.json)
	cfg, cfgErr := config.Load(codeCtx.TopLevel)
	if cfgErr != nil {
		ae, _ := errs.As(cfgErr)
		code := ""
		if ae != nil {
			code = ae.Code
		}
		remedy := "Run `git syspec init --mode embedded` or `git syspec init --mode remote --remote <url>`."
		if code != errs.ErrConfigNotFound {
			remedy = "Inspect .syspec.json or run `git syspec init --repair`."
		}
		addCheck(DoctorCheck{
			Name:        "config_valid",
			Status:      "fail",
			Message:     cfgErr.Error(),
			Remediation: remedy,
		})
	} else {
		addCheck(DoctorCheck{
			Name:    "config_valid",
			Status:  "ok",
			Message: fmt.Sprintf(".syspec.json valid (schemaVersion=%d, mode=%s, mappings=%d)", cfg.SchemaVersion, cfg.Specs.Mode, len(cfg.Mappings)),
			Details: map[string]any{
				"schemaVersion":     cfg.SchemaVersion,
				"mode":              cfg.Specs.Mode,
				"filterFingerprint": cfg.Specs.FilterFingerprint,
				"mappings":          len(cfg.Mappings),
			},
		})
	}

	// 5. locks_clean
	repoLock := filepath.Join(codeCtx.GitDir, "syspec.lock")
	cacheLock := specs.RemoteCacheLockPath(codeCtx.GitCommonDir)
	var lockIssues []string
	for _, lp := range []string{repoLock, cacheLock} {
		if _, err := os.Stat(lp); err == nil {
			lockIssues = append(lockIssues, lp)
		}
	}
	if len(lockIssues) > 0 {
		addCheck(DoctorCheck{
			Name:        "locks_clean",
			Status:      "warn",
			Message:     "lock file(s) present: " + strings.Join(lockIssues, ", "),
			Remediation: "Wait for any running git-syspec command to finish, or re-run with `--force-unlock` if stale (TTL " + lock.DefaultTTL.String() + ").",
			Details:     map[string]any{"locks": lockIssues},
		})
	} else {
		addCheck(DoctorCheck{
			Name:    "locks_clean",
			Status:  "ok",
			Message: "no active or stale lock files",
		})
	}

	// 6. agent_file
	var agentTargets []string
	if cfg != nil && len(cfg.AgentFiles) > 0 {
		agentTargets = append(agentTargets, cfg.AgentFiles...)
		if cfg.AgentFile != "" {
			found := false
			for _, f := range agentTargets {
				if f == cfg.AgentFile {
					found = true
					break
				}
			}
			if !found {
				agentTargets = append(agentTargets, cfg.AgentFile)
			}
		}
	} else {
		configured := ""
		if cfg != nil {
			configured = cfg.AgentFile
		}
		agentTargets = []string{configured}
	}
	var missingAgent, ambiguousAgent []string
	var okAgent []string
	for _, tgt := range agentTargets {
		hasBlock, ambig, resolvedRel, _ := agentmd.InspectMarkersForFile(codeCtx.TopLevel, tgt)
		if ambig {
			ambiguousAgent = append(ambiguousAgent, resolvedRel)
		} else if !hasBlock {
			missingAgent = append(missingAgent, resolvedRel)
		} else {
			okAgent = append(okAgent, resolvedRel)
		}
	}
	if len(ambiguousAgent) > 0 {
		addCheck(DoctorCheck{
			Name:        "agent_file",
			Status:      "fail",
			Message:     "ambiguous syspec markers in: " + strings.Join(ambiguousAgent, ", "),
			Remediation: "Fix duplicate or unclosed `<!-- syspec:start -->` / `<!-- syspec:end -->` markers manually, then re-run `git syspec init`.",
			Details:     map[string]any{"ambiguous": ambiguousAgent},
		})
	} else if len(missingAgent) > 0 {
		addCheck(DoctorCheck{
			Name:        "agent_file",
			Status:      "warn",
			Message:     "missing managed syspec block in: " + strings.Join(missingAgent, ", "),
			Remediation: "Run `git syspec init` to inject the managed `<!-- syspec:start -->` block.",
			Details:     map[string]any{"missing": missingAgent},
		})
	} else {
		addCheck(DoctorCheck{
			Name:    "agent_file",
			Status:  "ok",
			Message: "managed syspec markers valid in: " + strings.Join(okAgent, ", "),
			Details: map[string]any{"files": okAgent},
		})
	}

	// 7. pr_cli (informational)
	addCheck(checkPRCLI())

	// 8. remote_access (optional, only when --network is set)
	if opts.Network && cfg != nil && cfg.Specs.Mode == config.ModeRemote && cfg.Specs.URL != "" {
		if err := runner.CheckRemoteAccess(ctx, cfg.Specs.URL); err != nil {
			addCheck(DoctorCheck{
				Name:        "remote_access",
				Status:      "fail",
				Message:     err.Error(),
				Remediation: "Verify network connectivity and Git credential helper / SSH key configuration for the remote specs repository.",
			})
		} else {
			addCheck(DoctorCheck{
				Name:    "remote_access",
				Status:  "ok",
				Message: "remote specs repository reachable",
			})
		}
	}

	return rep
}

func checkPRCLI() DoctorCheck {
	var found []string
	if p, err := exec.LookPath("gh"); err == nil {
		found = append(found, "gh ("+p+")")
	}
	if p, err := exec.LookPath("glab"); err == nil {
		found = append(found, "glab ("+p+")")
	}
	if len(found) == 0 {
		return DoctorCheck{
			Name:        "pr_cli",
			Status:      "warn",
			Message:     "neither `gh` nor `glab` found in PATH (optional; needed only for `propose --create-pr`)",
			Remediation: "Install GitHub CLI (`gh`) or GitLab CLI (`glab`) to enable automatic PR creation.",
		}
	}
	return DoctorCheck{
		Name:    "pr_cli",
		Status:  "ok",
		Message: "PR CLI available: " + strings.Join(found, ", "),
	}
}
