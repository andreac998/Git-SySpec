package drift

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

// StartOptions configures `git syspec start` (claim or release BUILDING status).
type StartOptions struct {
	Spec         string
	Assignee     string
	Branch       string
	Note         string
	Force        bool
	Cancel       bool
	Stage        bool
	CommitConfig bool
	ForceUnlock  bool
}

// StartResult is the structured output of `git syspec start`.
type StartResult struct {
	SpecPath        string               `json:"specPath"`
	Action          string               `json:"action"` // "started", "updated", "cancelled", "unchanged"
	Status          string               `json:"status"` // "BUILDING", "UNKNOWN", "ALIGNED", "SPEC_DRIFT"
	Building        *config.BuildingInfo `json:"building,omitempty"`
	CommitSHA       string               `json:"commitSha,omitempty"`
	Staged          bool                 `json:"staged"`
	Committed       bool                 `json:"committed,omitempty"`
	ConfigCommitSHA string               `json:"configCommitSha,omitempty"`
	ConfigDirty     bool                 `json:"configDirty"`
	Warnings        []errs.Warning       `json:"-"`
}

// StartSpec transitions a specification into BUILDING status (or releases it with Cancel: true).
func StartSpec(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	opts StartOptions,
) (*StartResult, error) {
	if err := security.ValidateSpecArg(opts.Spec); err != nil {
		return nil, err
	}
	if opts.Assignee != "" {
		if err := security.ValidateSafeArg("--assignee", opts.Assignee); err != nil {
			return nil, err
		}
	}
	if opts.Branch != "" {
		if err := security.ValidateRefArg("--branch", opts.Branch); err != nil {
			return nil, err
		}
	}
	if opts.Note != "" {
		if err := security.ValidateSafeArg("--note", opts.Note); err != nil {
			return nil, err
		}
	}

	fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "start", opts.ForceUnlock, lock.DefaultTTL)
	if err != nil {
		return nil, err
	}
	defer fl.Release()

	var warnings []errs.Warning
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale repository lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, err
	}

	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, false, opts.ForceUnlock)
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, idxRes.Warnings...)

	candidates := make([]config.SpecCandidate, 0, len(idxRes.Specs))
	for _, s := range idxRes.Specs {
		candidates = append(candidates, s.ToCandidate())
	}

	specCand, resolveErr := config.ResolveSpec(candidates, opts.Spec, "")
	if resolveErr != nil {
		if !opts.Cancel {
			return nil, resolveErr
		}
		// Allow --cancel to clean up a building mapping even if the spec was removed upstream.
		normPath, nErr := security.NormalizeRelativeWithin(opts.Spec)
		if nErr != nil {
			return nil, resolveErr
		}
		prev := cfg.FindMappingByPath(normPath)
		if prev == nil {
			return nil, resolveErr
		}
		specCand = config.SpecCandidate{
			SpecPath: prev.SpecPath,
			Kind:     prev.Kind,
		}
	}

	res := &StartResult{
		SpecPath: specCand.SpecPath,
		Warnings: warnings,
	}

	prev := cfg.FindMappingByPath(specCand.SpecPath)

	if opts.Cancel {
		if prev == nil || (prev.Status != config.MappingStatusBuilding && prev.Building == nil) {
			res.Action = "unchanged"
			if prev == nil || prev.CommitSHA == "" {
				res.Status = errs.StatusUnknown
			} else if specCand.SpecSHA256 != "" && prev.SpecSHA256 != specCand.SpecSHA256 {
				res.Status = errs.StatusSpecDrift
				res.CommitSHA = prev.CommitSHA
			} else {
				res.Status = errs.StatusAligned
				res.CommitSHA = prev.CommitSHA
			}
			res.ConfigDirty = isConfigDirty(ctx, runner, codeCtx.TopLevel)
			return res, nil
		}

		res.Action = "cancelled"
		if prev.CommitSHA == "" {
			cfg.RemoveMappingByPath(specCand.SpecPath)
			res.Status = errs.StatusUnknown
		} else {
			updated := *prev
			updated.Status = ""
			updated.Building = nil
			cfg.UpsertMapping(updated)
			res.CommitSHA = updated.CommitSHA
			if specCand.SpecSHA256 != "" && updated.SpecSHA256 != specCand.SpecSHA256 {
				res.Status = errs.StatusSpecDrift
			} else {
				res.Status = errs.StatusAligned
			}
		}
	} else {
		assignee := strings.TrimSpace(opts.Assignee)
		if assignee == "" {
			assignee = runner.UserIdentity(ctx, codeCtx.TopLevel)
		}
		branch := strings.TrimSpace(opts.Branch)
		if branch == "" && !codeCtx.DetachedHead && !codeCtx.UnbornHead {
			branch = codeCtx.HeadBranch
		}
		note := strings.TrimSpace(opts.Note)

		action := "started"
		if prev != nil && prev.Status == config.MappingStatusBuilding && prev.Building != nil {
			if !opts.Force && prev.Building.Assignee != "" && !strings.EqualFold(prev.Building.Assignee, assignee) {
				return nil, errs.New(
					errs.ErrSpecAlreadyBuilding,
					"spec "+specCand.SpecPath+" is already in BUILDING status (assigned to "+prev.Building.Assignee+"); use --force to reassign",
				).WithDetails(map[string]any{
					"specPath":  specCand.SpecPath,
					"assignee":  prev.Building.Assignee,
					"branch":    prev.Building.Branch,
					"startedAt": prev.Building.StartedAt,
				})
			}
			action = "updated"
		}

		nowUTC := time.Now().UTC().Format(time.RFC3339)
		startedAt := nowUTC
		if action == "updated" && prev != nil && prev.Building != nil && prev.Building.StartedAt != "" &&
			strings.EqualFold(prev.Building.Assignee, assignee) {
			startedAt = prev.Building.StartedAt
		}
		if note == "" && action == "updated" && prev != nil && prev.Building != nil &&
			strings.EqualFold(prev.Building.Assignee, assignee) {
			note = prev.Building.Note
		}

		bInfo := &config.BuildingInfo{
			Assignee:         assignee,
			Branch:           branch,
			StartedAt:        startedAt,
			TargetSpecSHA256: specCand.SpecSHA256,
			Note:             note,
		}

		var updated config.Mapping
		if prev != nil {
			updated = *prev
			updated.Kind = specCand.Kind
			updated.LFSPointer = specCand.LFSPointer
			if updated.CommitSHA == "" {
				updated.SpecSHA256 = specCand.SpecSHA256
				updated.FilterFingerprint = cfg.Specs.Filters.Fingerprint()
			}
		} else {
			updated = config.Mapping{
				SpecPath:          specCand.SpecPath,
				Kind:              specCand.Kind,
				SpecSHA256:        specCand.SpecSHA256,
				FilterFingerprint: cfg.Specs.Filters.Fingerprint(),
				LFSPointer:        specCand.LFSPointer,
			}
		}
		updated.Status = config.MappingStatusBuilding
		updated.Building = bInfo

		cfg.UpsertMapping(updated)
		res.Action = action
		res.Status = errs.StatusBuilding
		res.Building = bInfo
		res.CommitSHA = updated.CommitSHA
	}

	if err := config.Save(codeCtx.TopLevel, cfg); err != nil {
		return nil, err
	}

	if opts.CommitConfig {
		msg := "chore(syspec): start " + res.SpecPath
		if opts.Cancel {
			msg = "chore(syspec): cancel " + res.SpecPath
		}
		sha, didCommit, cErr := runner.CommitFile(ctx, codeCtx.TopLevel, config.ConfigFileName, msg)
		if cErr != nil {
			return nil, cErr
		}
		res.Committed = didCommit
		res.ConfigCommitSHA = sha
		res.Staged = didCommit
	} else if opts.Stage {
		if addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: codeCtx.TopLevel}, []string{"add"}, []string{config.ConfigFileName}); addErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed staging .syspec.json: "+addRes.StderrStr(), addErr)
		}
		res.Staged = true
	}

	res.ConfigDirty = isConfigDirty(ctx, runner, codeCtx.TopLevel)
	return res, nil
}

func isConfigDirty(ctx context.Context, runner *gitx.Runner, repoTopLevel string) bool {
	statusRes, err := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: repoTopLevel}, []string{"status", "--porcelain=v1"}, []string{config.ConfigFileName})
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(statusRes.Stdout)) != ""
}
