package cli

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/agentmd"
	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

func (a *App) runInit(ctx context.Context, args []string, jsonMode bool) int {
	pf, err := ParseFlags(args, []FlagSpec{
		{Name: "--mode"},
		{Name: "--remote"},
		{Name: "--ref"},
		{Name: "--embedded-dir"},
		{Name: "--specs", Repeatable: true},
		{Name: "--dir", Repeatable: true},
		{Name: "--base-branch"},
		{Name: "--repo-scope"},
		{Name: "--this-repo", IsBool: true},
		{Name: "--all-repos", IsBool: true},
		{Name: "--agent-file"},
		{Name: "--agent-preset", Repeatable: true},
		{Name: "--mcp", IsBool: true},
		{Name: "--template"},
		{Name: "--shared-files", Repeatable: true},
		{Name: "--include", Repeatable: true},
		{Name: "--exclude", Repeatable: true},
		{Name: "--symlink-policy"},
		{Name: "--repair", IsBool: true},
		{Name: "--force-unlock", IsBool: true},
		{Name: "--timeout"},
		{Name: "--json", IsBool: true},
	})
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    toAppError(err),
		})
	}
	if len(pf.Positionals) > 1 {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+pf.Positionals[1]),
		})
	}

	runner, err := a.applyTimeoutFlag(pf)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    toAppError(err),
		})
	}
	if err := runner.CheckGitAvailable(ctx); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    toAppError(err),
		})
	}

	codeCtx, err := runner.ResolveRepoContext(ctx, a.WorkDir)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    toAppError(err),
		})
	}

	var warnings []errs.Warning
	if codeCtx.UnbornHead {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnUnbornHead,
			Message: "repository has no commits yet; create an initial commit before running 'git syspec mark'",
		})
	}

	// Acquire repository config lock
	forceUnlock := pf.Bools["--force-unlock"]
	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "init", forceUnlock, lock.DefaultTTL)
	if err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Error:    toAppError(err),
		})
	}
	defer fl.Release()
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale repository lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	// Load existing config if present (supports idempotency and embedded <-> remote migration)
	var existingCfg *config.Config
	migrated := false
	repaired := false
	loaded, loadErr := config.Load(codeCtx.TopLevel)
	if loadErr == nil {
		existingCfg = loaded
	} else {
		ae, _ := errs.As(loadErr)
		if ae != nil && ae.Code == errs.ErrConfigNotFound {
			// Fresh init
		} else if ae != nil && ae.Code == errs.ErrConfigCorrupted && pf.Bools["--repair"] {
			repaired = true
		} else {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command:  "init",
				OK:       false,
				ExitCode: errs.ExitError,
				Warnings: warnings,
				Error:    toAppError(loadErr),
			})
		}
	}

	// Determine target mode (supports zero-arg embedded default and positional <remote-url|embedded-dir>)
	mode := strings.ToLower(strings.TrimSpace(pf.Strings["--mode"]))
	remoteURL := strings.TrimSpace(pf.Strings["--remote"])
	embeddedDir := strings.TrimSpace(pf.Strings["--embedded-dir"])
	pinnedRef := strings.TrimSpace(pf.Strings["--ref"])

	if len(pf.Positionals) == 1 {
		posTarget := strings.TrimSpace(pf.Positionals[0])
		inferredMode := ClassifyInitTarget(codeCtx.TopLevel, posTarget)
		if mode != "" && mode != inferredMode {
			// Allow explicit --mode remote with any local path (e.g. non-bare repo path)
			if mode == config.ModeRemote {
				inferredMode = config.ModeRemote
			} else {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command:  "init",
					OK:       false,
					ExitCode: errs.ExitError,
					Warnings: warnings,
					Error:    errs.New(errs.ErrInvalidArgument, "positional target "+posTarget+" conflicts with --mode "+mode),
				})
			}
		}
		if inferredMode == config.ModeRemote {
			if remoteURL != "" || embeddedDir != "" {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command:  "init",
					OK:       false,
					ExitCode: errs.ExitError,
					Warnings: warnings,
					Error:    errs.New(errs.ErrInvalidArgument, "cannot combine positional target with --remote or --embedded-dir"),
				})
			}
			mode = config.ModeRemote
			remoteURL = posTarget
		} else {
			if embeddedDir != "" || remoteURL != "" {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command:  "init",
					OK:       false,
					ExitCode: errs.ExitError,
					Warnings: warnings,
					Error:    errs.New(errs.ErrInvalidArgument, "cannot combine positional target with --embedded-dir or --remote"),
				})
			}
			mode = config.ModeEmbedded
			embeddedDir = posTarget
		}
	}

	if mode == "" {
		if remoteURL != "" {
			mode = config.ModeRemote
		} else if embeddedDir != "" {
			mode = config.ModeEmbedded
		} else if existingCfg != nil {
			mode = existingCfg.Specs.Mode
		} else {
			// Zero-flag fresh init defaults to isolated embedded mode in `.specs`
			mode = config.ModeEmbedded
		}
	}
	if mode != config.ModeRemote && mode != config.ModeEmbedded {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command:  "init",
			OK:       false,
			ExitCode: errs.ExitError,
			Warnings: warnings,
			Error:    errs.New(errs.ErrInvalidArgument, "--mode must be 'remote' or 'embedded'"),
		})
	}

	var cfg config.Config
	if existingCfg != nil {
		cfg = *existingCfg
		if existingCfg.Specs.Mode != mode {
			migrated = true
		}
	} else {
		cfg = config.Config{
			Schema:        config.DefaultSchemaURL,
			SchemaVersion: config.CurrentSchemaVersion,
			HistoryLimit:  config.DefaultHistoryLimit,
			Specs: config.SpecsConfig{
				Filters: canon.DefaultFilterRules(),
			},
			Mappings: []config.Mapping{},
		}
	}

	// Update optional baseBranch, agentFile, template, sharedFiles, specRoots, filters
	if bb := strings.TrimSpace(pf.Strings["--base-branch"]); bb != "" {
		if err := security.ValidateRefArg("--base-branch", bb); err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		cfg.BaseBranch = bb
	} else if existingCfg == nil && cfg.BaseBranch == "" && !codeCtx.UnbornHead {
		if detected := runner.DetectDefaultBranch(ctx, codeCtx.TopLevel, codeCtx.HeadBranch); detected != "" {
			cfg.BaseBranch = detected
		}
	}
	if pf.Bools["--this-repo"] && pf.Bools["--all-repos"] {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
			Error: errs.New(errs.ErrInvalidArgument, "cannot combine --this-repo and --all-repos"),
		})
	}
	if rs := strings.ToLower(strings.TrimSpace(pf.Strings["--repo-scope"])); rs != "" {
		if rs != config.RepoScopeAll && rs != config.RepoScopeThisRepo {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "--repo-scope must be 'all' or 'this-repo'"),
			})
		}
		if (pf.Bools["--this-repo"] && rs != config.RepoScopeThisRepo) || (pf.Bools["--all-repos"] && rs != config.RepoScopeAll) {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "--repo-scope conflicts with --this-repo / --all-repos"),
			})
		}
		cfg.RepoScope = rs
	} else if pf.Bools["--this-repo"] {
		cfg.RepoScope = config.RepoScopeThisRepo
	} else if pf.Bools["--all-repos"] {
		cfg.RepoScope = config.RepoScopeAll
	} else if mode == config.ModeRemote && (existingCfg == nil || migrated) && cfg.RepoScope == "" {
		// Default fresh remote setups to `this-repo` (1:1 identical to `all`, 1:N zero-flag)
		cfg.RepoScope = config.RepoScopeThisRepo
	}
	if af := strings.TrimSpace(pf.Strings["--agent-file"]); af != "" {
		normAF, afErr := security.NormalizeSpecPath(codeCtx.TopLevel, af)
		if afErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(afErr),
			})
		}
		cfg.AgentFile = normAF
	}
	templateName := strings.ToLower(strings.TrimSpace(pf.Strings["--template"]))
	if templateName != "" && templateName != agentmd.TemplateNone && templateName != agentmd.TemplateStandard {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
			Error: errs.New(errs.ErrInvalidArgument, "--template must be 'none' or 'standard'"),
		})
	}
	if rawShared := SplitCommaOrRepeat(pf.Multi["--shared-files"]); len(rawShared) > 0 {
		cfg.SharedFiles = rawShared
	}
	rawSpecs := SplitCommaOrRepeat(pf.Multi["--specs"])
	rawDirs := SplitCommaOrRepeat(pf.Multi["--dir"])
	if len(rawSpecs) > 0 || len(rawDirs) > 0 {
		normRoots := make([]string, 0, len(rawSpecs)+len(rawDirs))
		for _, rs := range rawSpecs {
			np, pErr := security.NormalizeSpecRootPattern(rs)
			if pErr != nil {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(pErr),
				})
			}
			normRoots = append(normRoots, np)
		}
		for _, d := range rawDirs {
			trimmed := strings.TrimSuffix(strings.TrimSpace(d), "/")
			if trimmed == "" || trimmed == "." {
				continue
			}
			nd, dErr := security.NormalizeRelativeWithin(trimmed)
			if dErr != nil {
				return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
					Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(dErr),
				})
			}
			normRoots = append(normRoots, nd+"/**/*")
		}
		cfg.Specs.SpecRoots = normRoots
	}
	if inc := SplitCommaOrRepeat(pf.Multi["--include"]); len(inc) > 0 {
		cfg.Specs.Filters.Include = inc
	}
	if exc := SplitCommaOrRepeat(pf.Multi["--exclude"]); len(exc) > 0 {
		cfg.Specs.Filters.Exclude = exc
	}
	if sp := strings.ToLower(strings.TrimSpace(pf.Strings["--symlink-policy"])); sp != "" {
		if sp != canon.SymlinkPolicyExclude && sp != canon.SymlinkPolicyHashTarget {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "--symlink-policy must be 'exclude' or 'hash-target'"),
			})
		}
		cfg.Specs.Filters.SymlinkPolicy = sp
	}

	// Configure specs provider and index perimeter
	var idxRes *specs.IndexResult
	if mode == config.ModeRemote {
		if remoteURL == "" {
			remoteURL = cfg.Specs.URL
		}
		if remoteURL == "" {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings,
				Error: errs.New(errs.ErrInvalidArgument, "--remote <url-or-path> is required for remote mode"),
			})
		}
		if err := security.ValidateRemoteURL(remoteURL); err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		autoDetectRef := false
		if pinnedRef == "" {
			if cfg.Specs.PinnedRef != "" {
				pinnedRef = cfg.Specs.PinnedRef
			} else {
				pinnedRef = "HEAD"
				autoDetectRef = true
			}
		}
		cacheDir, resolvedCommit, cacheWarns, err := specs.EnsureRemoteCache(ctx, runner, codeCtx.GitCommonDir, remoteURL, pinnedRef, forceUnlock)
		warnings = append(warnings, cacheWarns...)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		if autoDetectRef {
			pinnedRef = specs.DetectRemoteDefaultBranch(ctx, runner, cacheDir)
		}
		cfg.Specs.Mode = config.ModeRemote
		cfg.Specs.URL = remoteURL
		cfg.Specs.EmbeddedDir = ""
		cfg.Specs.PinnedRef = pinnedRef
		cfg.Specs.ResolvedCommit = resolvedCommit
		cfg.Normalize()

		idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, &cfg, false, forceUnlock)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
	} else {
		if embeddedDir == "" {
			if cfg.Specs.EmbeddedDir != "" {
				embeddedDir = cfg.Specs.EmbeddedDir
			} else {
				embeddedDir = ".specs"
			}
		}
		normDir, _, headCommit, err := specs.InitEmbedded(ctx, runner, codeCtx.TopLevel, embeddedDir)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		cfg.Specs.Mode = config.ModeEmbedded
		cfg.Specs.EmbeddedDir = normDir
		cfg.Specs.URL = ""
		cfg.Specs.PinnedRef = ""
		cfg.Specs.ResolvedCommit = headCommit
		cfg.Normalize()

		idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, &cfg)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
	}
	warnings = append(warnings, idxRes.Warnings...)

	// Validate --agent-preset early before mutating config
	rawPresets := SplitCommaOrRepeat(pf.Multi["--agent-preset"])
	var expandedPresets []agentmd.PresetSpec
	if len(rawPresets) > 0 {
		var pErr error
		expandedPresets, pErr = agentmd.ExpandPresetsForRepo(codeCtx.TopLevel, rawPresets)
		if pErr != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(pErr),
			})
		}
	}

	// Atomically write .syspec.json after agent preset injection determines agentFiles
	var agentRes agentmd.InjectResult
	var agentResults []agentmd.InjectResult
	if len(rawPresets) > 0 {
		var relPaths []string
		agentRes, agentResults, relPaths, err = agentmd.InjectPresets(codeCtx.TopLevel, rawPresets, cfg.AgentFile, templateName)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		cfg.AgentFiles = relPaths
		cfg.Normalize()
	} else {
		agentRes, err = agentmd.InjectWithOptions(codeCtx.TopLevel, agentmd.InjectOptions{
			AgentFile: cfg.AgentFile,
			Template:  templateName,
		})
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
		agentResults = []agentmd.InjectResult{agentRes}
	}

	var mcpResults []agentmd.InjectResult
	if pf.Bools["--mcp"] {
		mcpPresets := expandedPresets
		if len(mcpPresets) == 0 {
			mcpPresets, _ = agentmd.ExpandPresetsForRepo(codeCtx.TopLevel, []string{agentmd.PresetAuto})
		}
		mcpResults, err = agentmd.InjectMCPConfigsForPresets(codeCtx.TopLevel, mcpPresets)
		if err != nil {
			return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
				Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
			})
		}
	}

	// Atomically write .syspec.json
	if err := config.Save(codeCtx.TopLevel, &cfg); err != nil {
		return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
			Command: "init", OK: false, ExitCode: errs.ExitError, Warnings: warnings, Error: toAppError(err),
		})
	}

	data := map[string]any{
		"configPath":        config.Path(codeCtx.TopLevel),
		"mode":              cfg.Specs.Mode,
		"url":               cfg.Specs.URL,
		"embeddedDir":       cfg.Specs.EmbeddedDir,
		"pinnedRef":         cfg.Specs.PinnedRef,
		"resolvedCommit":    cfg.Specs.ResolvedCommit,
		"filterFingerprint": cfg.Specs.FilterFingerprint,
		"migrated":          migrated,
		"repaired":          repaired,
		"preservedMappings": len(cfg.Mappings),
		"indexedSpecs":      idxRes.Specs,
		"agentMd":           agentRes,
		"agentFiles":        agentResults,
	}
	if len(mcpResults) > 0 {
		data["mcpFiles"] = mcpResults
	}

	return WriteResponse(a.Stdout, a.Stderr, jsonMode, Envelope{
		Command:  "init",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: warnings,
		Data:     data,
	})
}
