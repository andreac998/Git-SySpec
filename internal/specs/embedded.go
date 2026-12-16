package specs

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// InitEmbedded initializes (or attaches to) an isolated embedded specs Git repository
// at embeddedDir inside codeRepoTopLevel and ensures it is ignored by parent .gitignore.
func InitEmbedded(
	ctx context.Context,
	runner *gitx.Runner,
	codeRepoTopLevel string,
	embeddedDir string,
) (normRelDir string, absDir string, headCommit string, err error) {
	normRelDir, err = security.NormalizeSpecPath(codeRepoTopLevel, embeddedDir)
	if err != nil {
		return "", "", "", err
	}
	absDir, err = security.JoinWithinRoot(codeRepoTopLevel, normRelDir)
	if err != nil {
		return "", "", "", err
	}

	if err := os.MkdirAll(absDir, 0755); err != nil {
		return "", "", "", errs.Wrap(errs.ErrInternal, "cannot create embedded specs directory", err)
	}

	// Initialize isolated git repository inside <specsDir> if not already a git repo
	if _, err := os.Stat(filepath.Join(absDir, ".git")); os.IsNotExist(err) {
		if res, initErr := runner.Run(ctx, gitx.RunOptions{Dir: absDir}, "init"); initErr != nil {
			return "", "", "", errs.Wrap(errs.ErrGitCommandFailed, "failed initializing embedded specs git repo: "+res.StderrStr(), initErr)
		}
		// Set default branch to main in a Git 2.20+ compatible way
		_, _ = runner.Run(ctx, gitx.RunOptions{Dir: absDir}, "symbolic-ref", "HEAD", "refs/heads/main")
	}

	// Ensure <embeddedDir>/ is excluded in parent repository .gitignore
	if err := ensureParentGitignore(codeRepoTopLevel, normRelDir); err != nil {
		return "", "", "", err
	}

	// Resolve HEAD if born
	if sha, revErr := runner.ResolveCommit(ctx, gitx.RunOptions{Dir: absDir}, "HEAD"); revErr == nil {
		headCommit = sha
	}

	return normRelDir, absDir, headCommit, nil
}

func ensureParentGitignore(repoTopLevel, relDir string) error {
	gitignorePath := filepath.Join(repoTopLevel, ".gitignore")
	entry := strings.TrimSuffix(relDir, "/") + "/"
	entryAlt := strings.TrimSuffix(relDir, "/")

	raw, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return errs.Wrap(errs.ErrInternal, "cannot read parent .gitignore", err)
	}

	content := string(raw)
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == entry || trimmed == "/"+entry || trimmed == entryAlt || trimmed == "/"+entryAlt {
			return nil
		}
	}

	var updated string
	if strings.TrimSpace(content) == "" {
		updated = "# git-syspec embedded specs repository\n" + entry + "\n"
	} else {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		updated = content + "\n# git-syspec embedded specs repository\n" + entry + "\n"
	}
	if err := lock.WriteFileAtomic(gitignorePath, []byte(updated), 0644); err != nil {
		return errs.Wrap(errs.ErrInternal, "cannot update parent .gitignore", err)
	}
	return nil
}

// IndexEmbedded inspects and canonically hashes specifications inside the isolated
// embedded specs repository using `git -C <specsDir>`.
func IndexEmbedded(
	ctx context.Context,
	runner *gitx.Runner,
	codeCtx *gitx.RepoContext,
	cfg *config.Config,
) (*IndexResult, error) {
	absSpecsDir, err := security.JoinWithinRoot(codeCtx.TopLevel, cfg.Specs.EmbeddedDir)
	if err != nil {
		return nil, err
	}

	// Check presence of embedded directory; detect sparse-checkout before SPECS_REPO_NOT_FOUND
	info, statErr := os.Stat(absSpecsDir)
	if statErr != nil || !info.IsDir() {
		if codeCtx.SparseCheckout && codeCtx.HeadSHA != "" &&
			runner.PathExistsInTree(ctx, codeCtx.TopLevel, codeCtx.HeadSHA, cfg.Specs.EmbeddedDir) {
			return &IndexResult{
				SparseCheckoutActive: true,
				Warnings: []errs.Warning{{
					Code:    errs.WarnSparseCheckoutActive,
					Message: "embedded specs directory is hidden by sparse-checkout",
					Details: map[string]any{"embeddedDir": cfg.Specs.EmbeddedDir},
				}},
				CaseMismatches:    make(map[string]string),
				SparseHiddenPaths: make(map[string]bool),
			}, nil
		}
		return nil, errs.New(errs.ErrSpecsRepoNotFound, "embedded specs repository not found at "+cfg.Specs.EmbeddedDir).
			WithDetails(map[string]any{"embeddedDir": cfg.Specs.EmbeddedDir})
	}

	// Verify it is an isolated git repository (not inheriting parent .git)
	specsGitCtx, err := runner.ResolveRepoContext(ctx, absSpecsDir)
	if err != nil || strings.EqualFold(filepath.Clean(specsGitCtx.TopLevel), filepath.Clean(codeCtx.TopLevel)) {
		return nil, errs.New(errs.ErrSpecsRepoNotFound, "embedded specs directory is not an isolated Git repository: "+cfg.Specs.EmbeddedDir).
			WithDetails(map[string]any{"embeddedDir": cfg.Specs.EmbeddedDir})
	}

	dirtyCopy := specsGitCtx.Dirty
	result := &IndexResult{
		SpecsDirty:           &dirtyCopy,
		ResolvedCommit:       specsGitCtx.HeadSHA,
		SparseCheckoutActive: specsGitCtx.SparseCheckout,
		SpecsRepoDir:         absSpecsDir,
		CaseMismatches:       make(map[string]string),
		SparseHiddenPaths:    make(map[string]bool),
	}

	if specsGitCtx.SparseCheckout {
		result.Warnings = append(result.Warnings, errs.Warning{
			Code:    errs.WarnSparseCheckoutActive,
			Message: "sparse-checkout is active in embedded specs repository",
			Details: map[string]any{"embeddedDir": cfg.Specs.EmbeddedDir},
		})
	}

	filters := cfg.Specs.Filters.Normalized()
	var hashedEntries []rawFileEntry
	submoduleWarned := false

	walkErr := filepath.WalkDir(absSpecsDir, func(fullPath string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if fullPath == absSpecsDir {
			return nil
		}
		relOS, err := filepath.Rel(absSpecsDir, fullPath)
		if err != nil {
			return nil
		}
		relPosix := norm.NFC.String(strings.ReplaceAll(relOS, "\\", "/"))

		// Skip embedded .git metadata directory
		if d.IsDir() && (d.Name() == ".git" || relPosix == ".git") {
			return filepath.SkipDir
		}

		// Detect nested submodules inside embedded repo
		if sub, hit := gitx.IntersectsSubmodule(relPosix, specsGitCtx.Submodules); hit {
			if pathInSpecPerimeter(relPosix, cfg.Specs.SpecRoots) && !submoduleWarned {
				submoduleWarned = true
				result.Warnings = append(result.Warnings, errs.Warning{
					Code:    errs.WarnSubmodulePresent,
					Message: "submodule detected inside embedded specs perimeter; skipped",
					Details: map[string]any{"path": sub},
				})
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Explicit symlink handling (never follow symlinks outside perimeter or crash on broken links)
		if d.Type()&os.ModeSymlink != 0 {
			if filters.SymlinkPolicy == canon.SymlinkPolicyHashTarget && pathInSpecPerimeter(relPosix, cfg.Specs.SpecRoots) {
				target, lErr := os.Readlink(fullPath)
				if lErr == nil {
					hr, _ := canon.HashStream(strings.NewReader(target))
					hashedEntries = append(hashedEntries, rawFileEntry{Path: relPosix, HashResult: hr})
				}
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}

		if !pathInSpecPerimeter(relPosix, cfg.Specs.SpecRoots) {
			return nil
		}

		f, oErr := os.Open(fullPath)
		if oErr != nil {
			return oErr
		}
		var headBuf bytes.Buffer
		hr, hErr := canon.HashStream(io.TeeReader(f, &limitedWriter{w: &headBuf, remaining: specHeaderPeekBytes}))
		_ = f.Close()
		if hErr != nil {
			return hErr
		}
		if hr.IsLFSPointer {
			result.Warnings = append(result.Warnings, errs.Warning{
				Code:    errs.WarnLFSPointerDetected,
				Message: "Git LFS pointer detected; hashed deterministically on pointer metadata",
				Details: map[string]any{"specPath": relPosix, "lfsOid": hr.LFSOID, "lfsSize": hr.LFSSize},
			})
		}
		var targetRepos []string
		if !hr.IsBinary && !hr.IsLFSPointer {
			targetRepos = ExtractTargetRepos(headBuf.String())
		}
		hashedEntries = append(hashedEntries, rawFileEntry{
			Path:        relPosix,
			HashResult:  hr,
			TargetRepos: targetRepos,
		})
		return nil
	})
	if walkErr != nil {
		return nil, errs.Wrap(errs.ErrInternal, "failed walking embedded specs directory", walkErr)
	}

	result.Specs = buildIndexedSpecs(hashedEntries, cfg.Specs.SpecRoots, filters)

	// Check CASE_MISMATCH and SPARSE_CHECKOUT_ACTIVE for registered mappings
	indexedPaths := make(map[string]bool, len(result.Specs))
	for _, s := range result.Specs {
		indexedPaths[s.SpecPath] = true
	}
	for _, m := range cfg.Mappings {
		if indexedPaths[m.SpecPath] {
			// Also verify actual on-disk casing for case-insensitive filesystems
			actual, mismatch, exists, cErr := security.CheckCaseMismatch(absSpecsDir, strings.TrimSuffix(m.SpecPath, "/"))
			if cErr == nil && exists && mismatch {
				if strings.HasSuffix(m.SpecPath, "/") {
					actual += "/"
				}
				result.CaseMismatches[m.SpecPath] = actual
			}
			continue
		}
		// Not found under exact path: check case mismatch first
		actual, mismatch, exists, cErr := security.CheckCaseMismatch(absSpecsDir, strings.TrimSuffix(m.SpecPath, "/"))
		if cErr == nil && exists && mismatch {
			if strings.HasSuffix(m.SpecPath, "/") {
				actual += "/"
			}
			result.CaseMismatches[m.SpecPath] = actual
			continue
		}
		// Check if hidden by sparse-checkout inside embedded specs repo
		if specsGitCtx.SparseCheckout && specsGitCtx.HeadSHA != "" {
			if runner.PathExistsInTree(ctx, absSpecsDir, specsGitCtx.HeadSHA, strings.TrimSuffix(m.SpecPath, "/")) {
				result.SparseHiddenPaths[m.SpecPath] = true
			}
		}
	}

	return result, nil
}
