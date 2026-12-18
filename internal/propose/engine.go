package propose

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/propose/pr"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

var slugNonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// Options controls `git syspec propose`.
type Options struct {
	SpecQuery   string
	NewSpec     bool
	Content     string // Optional inline content (e.g. from --stdin or MCP)
	ContentFile string
	PatchFile   string
	TargetRepos []string // Optional canonical repo URLs to inject as YAML frontmatter on --new
	ThisRepo    bool     // Automatically include current code repository origin URL in frontmatter on --new
	AllRepos    bool     // Opt out of automatic this-repo frontmatter injection on --new when cfg.RepoScope == "this-repo"
	Message     string
	Title       string
	Body        string
	BaseSHA     string
	Push        bool
	CreatePR    bool
	Fetch       bool
	ForceUnlock bool
}

// Result summarizes the created or updated isolated proposal.
type Result struct {
	Action          string         `json:"action"` // "created", "updated", or "unchanged"
	Mode            string         `json:"mode"`
	SpecPath        string         `json:"specPath"`
	BaseSpecSHA256  string         `json:"baseSpecSha256"`
	Branch          string         `json:"branch"`
	CommitSHA       string         `json:"commitSha,omitempty"`
	PatchPath       string         `json:"patchPath,omitempty"`
	Pushed          bool           `json:"pushed"`
	PRCreated       bool           `json:"prCreated"`
	PRUpdated       bool           `json:"prUpdated,omitempty"`
	PRURL           string         `json:"prUrl,omitempty"`
	PRNumber        int            `json:"prNumber,omitempty"`
	PRProvider      string         `json:"prProvider,omitempty"`
	ManualPRURL     string         `json:"manualPrUrl,omitempty"`
	DegradedCode    string         `json:"degradedCode,omitempty"`
	DegradedMessage string         `json:"degradedMessage,omitempty"`
	Warnings        []errs.Warning `json:"-"`
}

// Run executes the hybrid proposal workflow (explicit --content-file/--patch for remote & embedded,
// plus local edits capture in embedded mode) with pre-flight guards and graceful push/PR degradation.
func Run(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	opts Options,
) (*Result, error) {
	if err := security.ValidateSpecArg(opts.SpecQuery); err != nil {
		return nil, err
	}
	contentSources := 0
	if opts.Content != "" {
		contentSources++
	}
	if opts.ContentFile != "" {
		contentSources++
	}
	if opts.PatchFile != "" {
		contentSources++
	}
	if contentSources > 1 {
		return nil, errs.New(errs.ErrInvalidArgument, "cannot combine --content-file, --stdin, and --patch; specify only one")
	}
	if opts.ContentFile != "" {
		if err := security.ValidateSafeArg("--content-file", opts.ContentFile); err != nil {
			return nil, err
		}
	}
	if opts.PatchFile != "" {
		if err := security.ValidateSafeArg("--patch", opts.PatchFile); err != nil {
			return nil, err
		}
	}
	if (len(opts.TargetRepos) > 0 || opts.ThisRepo || opts.AllRepos) && !opts.NewSpec {
		return nil, errs.New(errs.ErrInvalidArgument, "--repo, --this-repo, and --all-repos can only be used with --new")
	}
	if opts.ThisRepo && opts.AllRepos {
		return nil, errs.New(errs.ErrInvalidArgument, "cannot combine --this-repo and --all-repos")
	}

	var canonicalRepos []string
	seenRepos := make(map[string]struct{})
	addCanonicalRepo := func(raw string) error {
		c, ok := specs.CanonicalRepoURL(raw)
		if !ok {
			if err := security.ValidateRemoteURL(raw); err != nil {
				return err
			}
			return errs.New(errs.ErrInvalidArgument, "invalid repository URL: "+raw+" (expected canonical https:// or ssh Git URL)")
		}
		if _, dup := seenRepos[c]; !dup {
			seenRepos[c] = struct{}{}
			canonicalRepos = append(canonicalRepos, c)
		}
		return nil
	}
	for _, r := range opts.TargetRepos {
		if err := addCanonicalRepo(r); err != nil {
			return nil, err
		}
	}
	if opts.ThisRepo {
		origin := runner.OriginURL(ctx, codeCtx.TopLevel)
		if origin == "" {
			return nil, errs.New(errs.ErrInvalidArgument, "--this-repo requires a configured remote.origin.url in the code repository")
		}
		if err := addCanonicalRepo(origin); err != nil {
			return nil, err
		}
	} else if opts.NewSpec && !opts.AllRepos && len(opts.TargetRepos) == 0 && strings.EqualFold(cfg.RepoScope, config.RepoScopeThisRepo) {
		if origin := runner.OriginURL(ctx, codeCtx.TopLevel); origin != "" {
			if c, ok := specs.CanonicalRepoURL(origin); ok {
				if _, dup := seenRepos[c]; !dup {
					seenRepos[c] = struct{}{}
					canonicalRepos = append(canonicalRepos, c)
				}
			}
		}
	}
	sort.Strings(canonicalRepos)
	opts.TargetRepos = canonicalRepos

	// Index specs-repo (optionally fetching remote first) to validate upstream state
	var idx *specs.IndexResult
	var err error
	if cfg.Specs.Mode == config.ModeRemote {
		idx, err = specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, cfg, opts.Fetch, opts.ForceUnlock)
	} else {
		idx, err = specs.IndexEmbedded(ctx, runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}

	// Build candidate list from indexed specs and resolve target spec (existing or --new)
	candidates := make([]config.SpecCandidate, 0, len(idx.Specs))
	for _, s := range idx.Specs {
		candidates = append(candidates, s.ToCandidate())
	}

	var specCand config.SpecCandidate
	var baseSHA string

	if opts.NewSpec {
		normPath, pErr := security.NormalizeSpecPath("", opts.SpecQuery)
		if pErr != nil {
			return nil, pErr
		}
		for _, c := range candidates {
			if c.SpecPath == normPath || strings.TrimSuffix(c.SpecPath, "/") == normPath {
				return nil, errs.New(errs.ErrInvalidArgument, "specification already exists at "+normPath+"; omit --new to propose an update")
			}
		}
		// In remote mode with --fetch, check whether upstream already created this specPath
		if cfg.Specs.Mode == config.ModeRemote && idx.UpdateAvailable && idx.UpstreamLatest != "" {
			upstreamCfg := *cfg
			upstreamCfg.Specs.ResolvedCommit = idx.UpstreamLatest
			upstreamCfg.Specs.SpecRoots = nil // check entire upstream tree for collision
			if upIdx, uErr := specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, &upstreamCfg, false, opts.ForceUnlock); uErr == nil {
				for _, us := range upIdx.Specs {
					if us.SpecPath == normPath {
						return nil, errs.New(errs.CodeUpstreamSpecChanged, "specification already exists upstream at "+normPath).
							WithDetails(map[string]any{
								"specPath":           normPath,
								"upstreamSpecSha256": us.SpecSHA256,
								"upstreamCommit":     idx.UpstreamLatest,
							})
					}
				}
			}
		}
		specCand = config.SpecCandidate{
			SpecPath: normPath,
			Kind:     config.SpecKindFile,
		}
		baseSHA = ""
	} else {
		specCand, err = config.ResolveSpec(candidates, opts.SpecQuery, "")
		if err != nil {
			if ae, ok := errs.As(err); ok && ae.Code == errs.ErrSpecNotFound {
				return nil, errs.New(errs.ErrSpecNotFound, ae.Message+"; if creating a new specification, pass --new").WithDetails(ae.Details)
			}
			return nil, err
		}

		// Determine baseSpecSha256 and detect UPSTREAM_SPEC_CHANGED
		baseSHA = strings.ToLower(strings.TrimSpace(opts.BaseSHA))
		if baseSHA == "" {
			if m := cfg.FindMappingByPath(specCand.SpecPath); m != nil && m.SpecSHA256 != "" {
				baseSHA = m.SpecSHA256
			} else {
				baseSHA = specCand.SpecSHA256
			}
		}

		// For remote mode with --fetch, check if upstream latest differs from baseSpecSha256
		if cfg.Specs.Mode == config.ModeRemote && idx.UpdateAvailable && idx.UpstreamLatest != "" {
			upstreamCfg := *cfg
			upstreamCfg.Specs.ResolvedCommit = idx.UpstreamLatest
			if upIdx, uErr := specs.IndexRemote(ctx, runner, codeCtx.GitCommonDir, &upstreamCfg, false, opts.ForceUnlock); uErr == nil {
				for _, us := range upIdx.Specs {
					if us.SpecPath == specCand.SpecPath && us.SpecSHA256 != baseSHA {
						return nil, errs.New(errs.CodeUpstreamSpecChanged, "upstream specification changed since baseSpecSha256; sync before proposing").
							WithDetails(map[string]any{
								"specPath":           specCand.SpecPath,
								"baseSpecSha256":     baseSHA,
								"upstreamSpecSha256": us.SpecSHA256,
								"upstreamCommit":     idx.UpstreamLatest,
							})
					}
				}
			}
		} else if specCand.SpecSHA256 != baseSHA {
			// In embedded mode without explicit content/patch, local modification is expected!
			// Only flag UPSTREAM_SPEC_CHANGED when user supplied an explicit --content-file/--patch
			// or in remote mode where current spec hash drifted from mapped baseSpecSha256.
			if cfg.Specs.Mode == config.ModeRemote || opts.Content != "" || opts.ContentFile != "" || opts.PatchFile != "" {
				return nil, errs.New(errs.CodeUpstreamSpecChanged, "specification hash changed since baseSpecSha256; update base or sync first").
					WithDetails(map[string]any{
						"specPath":          specCand.SpecPath,
						"baseSpecSha256":    baseSHA,
						"currentSpecSha256": specCand.SpecSHA256,
					})
			}
		}
	}

	branchTag := baseSHA
	if opts.NewSpec && branchTag == "" {
		branchTag = "new"
	}
	branchName := buildProposalBranch(specCand.SpecPath, branchTag)
	commitMsg := strings.TrimSpace(opts.Message)
	if commitMsg == "" {
		if opts.NewSpec {
			commitMsg = "syspec: propose new spec " + specCand.SpecPath
		} else {
			commitMsg = "syspec: propose update to " + specCand.SpecPath
		}
	}

	var res *Result
	if cfg.Specs.Mode == config.ModeRemote {
		res, err = proposeRemote(ctx, runner, codeCtx, cfg, idx, specCand, baseSHA, branchName, commitMsg, opts)
	} else {
		res, err = proposeEmbedded(ctx, runner, codeCtx, cfg, idx, specCand, baseSHA, branchName, commitMsg, opts)
	}
	if err != nil {
		return nil, err
	}
	res.Warnings = append(idx.Warnings, res.Warnings...)

	// Persist local proposal metadata for openProposals continuity
	if err := saveProposalMetadata(codeCtx.GitDir, drift.ProposalMeta{
		SpecPath:       res.SpecPath,
		Branch:         res.Branch,
		PatchPath:      res.PatchPath,
		BaseSpecSHA256: res.BaseSpecSHA256,
		CommitSHA:      res.CommitSHA,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
		Mode:           res.Mode,
	}); err != nil {
		return nil, err
	}

	// Optional push & PR with graceful degradation (--create-pr implies --push)
	if opts.Push || opts.CreatePR {
		attemptPush(ctx, runner, cfg.Specs.Mode, idx.SpecsRepoDir, res)
	}
	if opts.CreatePR {
		attemptPR(ctx, runner, cfg, idx, res, commitMsg, opts)
	}

	return res, nil
}

func proposeRemote(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	idx *specs.IndexResult,
	specCand config.SpecCandidate,
	baseSHA string,
	branchName string,
	commitMsg string,
	opts Options,
) (*Result, error) {
	if opts.Content == "" && opts.ContentFile == "" && opts.PatchFile == "" {
		return nil, errs.New(errs.ErrInvalidArgument, "remote mode requires a content source: pass a file ('git syspec propose <spec> <file>'), pipe stdin, or use --content-file/--patch")
	}

	fl, err := lock.Acquire(specs.RemoteCacheLockPath(codeCtx.GitCommonDir), "propose-remote", opts.ForceUnlock, lock.DefaultTTL)
	if err != nil {
		return nil, err
	}
	defer fl.Release()

	var warnings []errs.Warning
	if fl.Recovered {
		warnings = append(warnings, errs.Warning{
			Code:    errs.WarnStaleLockRecovered,
			Message: "recovered stale shared remote cache lock",
			Details: map[string]any{"lockPath": fl.Path},
		})
	}

	cacheDir := idx.SpecsRepoDir
	// Check if proposal branch is already checked out in a worktree
	if wt, inUse := runner.CheckBranchInUse(ctx, cacheDir, branchName, ""); inUse {
		return nil, errs.New(errs.ErrBranchInUse, "proposal branch is already checked out in worktree "+wt).
			WithDetails(map[string]any{"branch": branchName, "worktree": wt})
	}

	// Check if branch already exists (created vs updated)
	action := "created"
	startPoint := idx.ResolvedCommit
	if existingSHA, revErr := runner.ResolveCommit(ctx, gitx.RunOptions{GitDir: cacheDir}, "refs/heads/"+branchName); revErr == nil && existingSHA != "" {
		action = "updated"
		startPoint = existingSHA
	}

	// Create ephemeral isolated worktree from bare cache
	tmpWT, err := os.MkdirTemp("", "syspec-propose-*")
	if err != nil {
		return nil, errs.Wrap(errs.ErrInternal, "failed creating temporary proposal worktree", err)
	}
	defer func() {
		_, _ = runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "worktree", "remove", "--force", tmpWT)
		_ = os.RemoveAll(tmpWT)
		_, _ = runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "worktree", "prune")
	}()

	if addRes, addErr := runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "worktree", "add", "--detach", tmpWT, startPoint); addErr != nil {
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed creating temporary proposal worktree: "+addRes.StderrStr(), addErr)
	}

	if err := applyProposalChanges(ctx, runner, tmpWT, specCand.SpecPath, opts); err != nil {
		return nil, err
	}

	allowUnchanged := action == "updated" && (opts.Push || opts.CreatePR)
	commitSHA, patchPath, unchanged, err := commitAndExportPatch(ctx, runner, codeCtx.TopLevel, tmpWT, codeCtx.GitDir, specCand.SpecPath, branchName, commitMsg, allowUnchanged)
	if err != nil {
		return nil, err
	}
	if unchanged {
		action = "unchanged"
	}

	// Update branch ref in bare cache atomically
	if upRes, upErr := runner.Run(ctx, gitx.RunOptions{GitDir: cacheDir}, "update-ref", "refs/heads/"+branchName, commitSHA); upErr != nil {
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed updating proposal branch ref: "+upRes.StderrStr(), upErr)
	}

	return &Result{
		Action:         action,
		Mode:           config.ModeRemote,
		SpecPath:       specCand.SpecPath,
		BaseSpecSHA256: baseSHA,
		Branch:         branchName,
		CommitSHA:      commitSHA,
		PatchPath:      patchPath,
		Warnings:       warnings,
	}, nil
}

func proposeEmbedded(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
	idx *specs.IndexResult,
	specCand config.SpecCandidate,
	baseSHA string,
	branchName string,
	commitMsg string,
	opts Options,
) (*Result, error) {
	specsDir := idx.SpecsRepoDir
	specsCtx, err := runner.ResolveRepoContext(ctx, specsDir)
	if err != nil {
		return nil, errs.Wrap(errs.ErrSpecsRepoNotFound, "embedded specs repository is invalid", err)
	}

	// Pre-flight 1: SPECS_WORKTREE_BUSY
	if op, busy := gitx.CheckWorktreeBusy(specsCtx.GitDir); busy {
		return nil, errs.New(errs.ErrSpecsWorktreeBusy, "embedded specs repository has an in-progress Git "+op+" operation").
			WithDetails(map[string]any{"operation": op, "specsDir": cfg.Specs.EmbeddedDir})
	}

	// Pre-flight 2: BRANCH_IN_USE in another worktree
	if wt, inUse := runner.CheckBranchInUse(ctx, specsDir, branchName, specsDir); inUse {
		return nil, errs.New(errs.ErrBranchInUse, "proposal branch is already checked out in another worktree: "+wt).
			WithDetails(map[string]any{"branch": branchName, "worktree": wt})
	}

	action := "created"
	if existingSHA, revErr := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: specsDir}, "refs/heads/"+branchName); revErr == nil && existingSHA != "" {
		action = "updated"
	}

	// Hybrid Mode A: explicit --content-file, --stdin, or --patch -> apply via clean temp worktree so user's <specsDir> stays untouched
	if opts.Content != "" || opts.ContentFile != "" || opts.PatchFile != "" {
		startPoint := specsCtx.HeadSHA
		if action == "updated" {
			startPoint = "refs/heads/" + branchName
		}
		if startPoint == "" {
			return nil, errs.New(errs.ErrUnbornHead, "embedded specs repository has no initial commit yet")
		}
		tmpWT, err := os.MkdirTemp("", "syspec-emb-propose-*")
		if err != nil {
			return nil, errs.Wrap(errs.ErrInternal, "failed creating temporary embedded worktree", err)
		}
		defer func() {
			_, _ = runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "worktree", "remove", "--force", tmpWT)
			_ = os.RemoveAll(tmpWT)
			_, _ = runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "worktree", "prune")
		}()

		if addRes, addErr := runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "worktree", "add", "--detach", tmpWT, startPoint); addErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed creating temporary worktree in embedded specs repo: "+addRes.StderrStr(), addErr)
		}
		if err := applyProposalChanges(ctx, runner, tmpWT, specCand.SpecPath, opts); err != nil {
			return nil, err
		}
		allowUnchanged := action == "updated" && (opts.Push || opts.CreatePR)
		commitSHA, patchPath, unchanged, err := commitAndExportPatch(ctx, runner, codeCtx.TopLevel, tmpWT, codeCtx.GitDir, specCand.SpecPath, branchName, commitMsg, allowUnchanged)
		if err != nil {
			return nil, err
		}
		if unchanged {
			action = "unchanged"
		}
		if upRes, upErr := runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "update-ref", "refs/heads/"+branchName, commitSHA); upErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed updating embedded proposal branch ref: "+upRes.StderrStr(), upErr)
		}
		return &Result{
			Action:         action,
			Mode:           config.ModeEmbedded,
			SpecPath:       specCand.SpecPath,
			BaseSpecSHA256: baseSHA,
			Branch:         branchName,
			CommitSHA:      commitSHA,
			PatchPath:      patchPath,
		}, nil
	}

	// Hybrid Mode B: capture local edits inside <specsDir> on isolated branch
	if specsCtx.HeadBranch != branchName {
		var coRes gitx.Result
		var coErr error
		if action == "updated" {
			coRes, coErr = runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "checkout", branchName)
		} else {
			coRes, coErr = runner.Run(ctx, gitx.RunOptions{Dir: specsDir}, "checkout", "-b", branchName)
		}
		if coErr != nil {
			return nil, errs.Wrap(errs.ErrGitCommandFailed, "failed switching embedded specs repo to proposal branch "+branchName+": "+coRes.StderrStr(), coErr)
		}
	}

	allowUnchanged := action == "updated" && (opts.Push || opts.CreatePR)
	commitSHA, patchPath, unchanged, err := commitAndExportPatch(ctx, runner, codeCtx.TopLevel, specsDir, codeCtx.GitDir, specCand.SpecPath, branchName, commitMsg, allowUnchanged)
	if err != nil {
		return nil, err
	}
	if unchanged {
		action = "unchanged"
	}

	return &Result{
		Action:         action,
		Mode:           config.ModeEmbedded,
		SpecPath:       specCand.SpecPath,
		BaseSpecSHA256: baseSHA,
		Branch:         branchName,
		CommitSHA:      commitSHA,
		PatchPath:      patchPath,
	}, nil
}

func applyProposalChanges(ctx context.Context, runner *gitx.Runner, workDir, specPath string, opts Options) error {
	if opts.Content != "" || opts.ContentFile != "" {
		var raw []byte
		if opts.Content != "" {
			raw = []byte(opts.Content)
		} else {
			var err error
			raw, err = os.ReadFile(opts.ContentFile)
			if err != nil {
				return errs.Wrap(errs.ErrInvalidArgument, "cannot read --content-file "+opts.ContentFile, err)
			}
		}
		if len(opts.TargetRepos) > 0 {
			raw = prependRepoFrontmatter(raw, opts.TargetRepos)
		}
		dst, err := security.JoinWithinRoot(workDir, specPath)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return errs.Wrap(errs.ErrInternal, "failed creating target spec directory", err)
		}
		if err := os.WriteFile(dst, raw, 0644); err != nil {
			return errs.Wrap(errs.ErrInternal, "failed writing proposed spec content", err)
		}
		return nil
	}

	if opts.PatchFile != "" {
		absPatch, err := filepath.Abs(opts.PatchFile)
		if err != nil {
			return errs.Wrap(errs.ErrInvalidArgument, "invalid --patch path", err)
		}
		res, err := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: workDir}, []string{"apply", "--index"}, []string{absPatch})
		if err != nil {
			return errs.Wrap(errs.ErrGitCommandFailed, "failed applying proposal patch: "+res.StderrStr(), err)
		}
	}
	return nil
}

func commitAndExportPatch(
	ctx context.Context,
	runner *gitx.Runner,
	codeTopLevel string,
	workDir string,
	codeGitDir string,
	specPath string,
	branchName string,
	commitMsg string,
	allowUnchanged bool,
) (string, string, bool, error) {
	// Stage only the targeted spec path
	addRes, addErr := runner.RunWithPathspecs(ctx, gitx.RunOptions{Dir: workDir}, []string{"add"}, []string{strings.TrimSuffix(specPath, "/")})
	if addErr != nil {
		return "", "", false, errs.Wrap(errs.ErrGitCommandFailed, "failed staging proposed spec changes: "+addRes.StderrStr(), addErr)
	}

	// Ensure there is something staged to commit (or reuse existing proposal tip if allowUnchanged)
	diffRes, diffErr := runner.Run(ctx, gitx.RunOptions{Dir: workDir}, "diff", "--cached", "--quiet")
	unchanged := false
	if diffErr == nil && diffRes.ExitCode == 0 {
		if !allowUnchanged {
			return "", "", false, errs.New(errs.ErrInvalidArgument, "no changes detected for specification "+specPath)
		}
		unchanged = true
	} else {
		commitEnv := resolveCommitIdentityEnv(ctx, runner, codeTopLevel, workDir)
		cRes, cErr := runner.Run(ctx, gitx.RunOptions{Dir: workDir, ExtraEnv: commitEnv}, "commit", "-m", commitMsg)
		if cErr != nil {
			return "", "", false, gitx.ClassifyCommitError(cRes.StderrStr(), cErr)
		}
	}

	commitSHA, err := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: workDir}, "HEAD")
	if err != nil {
		return "", "", false, err
	}

	// Export portable patch to <codeGitDir>/syspec/proposals/<slug>.patch
	pDir := drift.ProposalsDir(codeGitDir)
	if err := os.MkdirAll(pDir, 0755); err != nil {
		return "", "", false, errs.Wrap(errs.ErrInternal, "failed creating proposals directory", err)
	}
	safeFile := strings.ReplaceAll(branchName, "/", "_")
	patchPath := filepath.Join(pDir, safeFile+".patch")

	fpRes, fpErr := runner.Run(ctx, gitx.RunOptions{Dir: workDir}, "format-patch", "-1", "--stdout", commitSHA)
	if fpErr == nil {
		_ = lock.WriteFileAtomic(patchPath, fpRes.Stdout, 0644)
	}

	return commitSHA, patchPath, unchanged, nil
}

// resolveCommitIdentityEnv ensures git commit in ephemeral bare-cache worktrees succeeds
// even when user.name/user.email are configured only on the code repo (e.g., CI runners).
func resolveCommitIdentityEnv(ctx context.Context, runner *gitx.Runner, codeTopLevel, workDir string) []string {
	nameRes, _ := runner.Run(ctx, gitx.RunOptions{Dir: workDir}, "config", "--get", "user.name")
	emailRes, _ := runner.Run(ctx, gitx.RunOptions{Dir: workDir}, "config", "--get", "user.email")
	name := nameRes.StdoutStr()
	email := emailRes.StdoutStr()
	if name != "" && email != "" {
		return nil
	}
	if name == "" && codeTopLevel != "" {
		if r, err := runner.Run(ctx, gitx.RunOptions{Dir: codeTopLevel}, "config", "--get", "user.name"); err == nil {
			name = r.StdoutStr()
		}
	}
	if email == "" && codeTopLevel != "" {
		if r, err := runner.Run(ctx, gitx.RunOptions{Dir: codeTopLevel}, "config", "--get", "user.email"); err == nil {
			email = r.StdoutStr()
		}
	}
	if name == "" {
		name = "git-syspec"
	}
	if email == "" {
		email = "git-syspec@local"
	}
	return []string{
		"GIT_AUTHOR_NAME=" + name,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_COMMITTER_NAME=" + name,
		"GIT_COMMITTER_EMAIL=" + email,
	}
}

func saveProposalMetadata(codeGitDir string, meta drift.ProposalMeta) error {
	pDir := drift.ProposalsDir(codeGitDir)
	if err := os.MkdirAll(pDir, 0755); err != nil {
		return errs.Wrap(errs.ErrInternal, "cannot create proposals metadata dir", err)
	}
	safeFile := strings.ReplaceAll(meta.Branch, "/", "_")
	metaPath := filepath.Join(pDir, safeFile+".json")
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return errs.Wrap(errs.ErrInternal, "cannot serialize proposal metadata", err)
	}
	raw = append(raw, '\n')
	if err := lock.WriteFileAtomic(metaPath, raw, 0644); err != nil {
		return errs.Wrap(errs.ErrInternal, "cannot save proposal metadata", err)
	}
	return nil
}

func attemptPush(ctx context.Context, runner *gitx.Runner, mode, specsRepoDir string, res *Result) {
	opts := gitx.RunOptions{Network: true}
	if mode == config.ModeRemote {
		opts.GitDir = specsRepoDir
	} else {
		opts.Dir = specsRepoDir
	}
	pRes, err := runner.Run(ctx, opts, "push", "origin", "refs/heads/"+res.Branch+":refs/heads/"+res.Branch)
	if err == nil {
		res.Pushed = true
		return
	}
	stderr := pRes.StderrStr()
	if gitx.ClassifyAuthError(stderr) {
		res.DegradedCode = errs.ErrAuthRequired
		res.DegradedMessage = "push requires authentication; local proposal branch and patch were preserved (" + stderr + ")"
	} else {
		res.DegradedCode = errs.ErrPushFailed
		res.DegradedMessage = "push failed; local proposal branch and patch were preserved (" + stderr + ")"
	}
	res.Warnings = append(res.Warnings, errs.Warning{
		Code:    res.DegradedCode,
		Message: res.DegradedMessage,
	})
}

func attemptPR(ctx context.Context, runner *gitx.Runner, cfg *config.Config, idx *specs.IndexResult, res *Result, commitMsg string, opts Options) {
	if !res.Pushed {
		if res.DegradedCode == "" {
			res.DegradedCode = errs.ErrPRCLIUnavailable
			res.DegradedMessage = "PR creation skipped because proposal branch was not pushed; local branch and patch were preserved"
		}
		res.Warnings = append(res.Warnings, errs.Warning{
			Code:    errs.ErrPRCLIUnavailable,
			Message: "PR creation degraded because branch could not be pushed; open PR manually from branch " + res.Branch,
		})
		return
	}

	remoteURL := cfg.Specs.URL
	if cfg.Specs.Mode == config.ModeEmbedded {
		if uRes, err := runner.Run(ctx, gitx.RunOptions{Dir: idx.SpecsRepoDir}, "remote", "get-url", "origin"); err == nil {
			remoteURL = uRes.StdoutStr()
		}
	}

	baseBranch := pr.ResolveBaseBranch(ctx, runner, cfg.Specs.Mode, idx.SpecsRepoDir, cfg.Specs.PinnedRef)
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = commitMsg
	}
	body := strings.TrimSpace(opts.Body)
	if body == "" {
		baseInfo := res.BaseSpecSHA256
		if baseInfo == "" {
			baseInfo = "(new specification)"
		}
		body = fmt.Sprintf("## Specification Proposal (`git-syspec`)\n\n- **Spec Path:** `%s`\n- **Base Spec SHA-256:** `%s`\n- **Proposal Branch:** `%s`\n- **Proposal Commit:** `%s`\n\nGenerated automatically via `git syspec propose`.",
			res.SpecPath, baseInfo, res.Branch, res.CommitSHA)
	}

	prResp, err := pr.CreateOrUpdate(ctx, pr.Request{
		RemoteURL:  remoteURL,
		Branch:     res.Branch,
		BaseBranch: baseBranch,
		Title:      title,
		Body:       body,
		Timeout:    runner.NetworkTimeout,
	})
	res.PRProvider = prResp.Provider
	res.ManualPRURL = prResp.ManualURL
	if err != nil {
		code := errs.ErrPRCLIUnavailable
		if ae, ok := errs.As(err); ok {
			code = ae.Code
		}
		res.DegradedCode = code
		res.DegradedMessage = err.Error()
		res.Warnings = append(res.Warnings, errs.Warning{
			Code:    code,
			Message: err.Error(),
		})
		return
	}

	res.PRCreated = prResp.Created
	res.PRUpdated = prResp.Updated
	res.PRURL = prResp.URL
	res.PRNumber = prResp.Number
}

func buildProposalBranch(specPath, baseSHA string) string {
	slug := strings.ToLower(strings.TrimSuffix(specPath, "/"))
	slug = slugNonAlnumRe.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	if slug == "" {
		slug = "spec"
	}
	short := baseSHA
	if len(short) > 8 {
		short = short[:8]
	}
	if short == "" {
		short = "head"
	}
	return "syspec/" + slug + "-" + short
}

func prependRepoFrontmatter(raw []byte, repos []string) []byte {
	if len(repos) == 0 {
		return raw
	}
	text := strings.TrimPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\uFEFF")
	if strings.HasPrefix(text, "---\n") {
		return raw
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	if len(repos) == 1 {
		sb.WriteString("repo: ")
		sb.WriteString(repos[0])
		sb.WriteString("\n")
	} else {
		sb.WriteString("repos:\n")
		for _, r := range repos {
			sb.WriteString("  - ")
			sb.WriteString(r)
			sb.WriteString("\n")
		}
	}
	sb.WriteString("---\n\n")
	sb.WriteString(text)
	return []byte(sb.String())
}
