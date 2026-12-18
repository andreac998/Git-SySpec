package viewer

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

//go:embed assets/index.html
var embeddedAssets embed.FS

// Options configures the local read-only Spec Viewer HTTP server.
type Options struct {
	WorkDir     string
	InitialSpec string
	Port        int
	Fetch       bool
	RemoteURL   string
	Ref         string
	Dirs        []string
	ForceUnlock bool
	Runner      *gitx.Runner
}

var standaloneDefaultExcludes = []string{
	"README.md",
	"README",
	"LICENSE",
	"LICENSE.md",
	"LICENSE.txt",
	"CHANGELOG.md",
	"CONTRIBUTING.md",
	"CODE_OF_CONDUCT.md",
	"SECURITY.md",
	".gitignore",
	".gitattributes",
	".editorconfig",
}

// Collection groups viewer documents by domain (e.g. "specs" today, "notes" in future releases).
type Collection struct {
	ID    string       `json:"id"`
	Label string       `json:"label"`
	Items []ViewerItem `json:"items"`
}

// ViewerItem enriches a specification entry with mapping files and history for the UI.
type ViewerItem struct {
	SpecPath         string                `json:"specPath"`
	Kind             string                `json:"kind"`
	Status           string                `json:"status"`
	Branch           string                `json:"branch,omitempty"`
	CommitSHA        string                `json:"commitSha,omitempty"`
	MarkedAt         string                `json:"markedAt,omitempty"`
	TargetRepos      []string              `json:"targetRepos,omitempty"`
	ExpectedSHA256   string                `json:"expectedSha256,omitempty"`
	CurrentSHA256    string                `json:"currentSha256,omitempty"`
	Signals          []string              `json:"signals,omitempty"`
	Building         *config.BuildingInfo  `json:"building,omitempty"`
	FromPath         string                `json:"fromPath,omitempty"`
	ToPath           string                `json:"toPath,omitempty"`
	ActualCasePath   string                `json:"actualCasePath,omitempty"`
	ShiftedFiles     []string              `json:"shiftedFiles,omitempty"`
	RevertingCommit  string                `json:"revertingCommit,omitempty"`
	RevertedByMethod string                `json:"revertedByMethod,omitempty"`
	LFSPointer       bool                  `json:"lfsPointer,omitempty"`
	Files            []string              `json:"files,omitempty"`
	WatchedFiles     []string              `json:"watchedFiles,omitempty"`
	History          []config.HistoryEntry `json:"history,omitempty"`
}

// OverviewPayload is returned by GET /api/overview.
type OverviewPayload struct {
	Standalone        bool                 `json:"standalone"`
	Mode              string               `json:"mode"`
	RepoScope         string               `json:"repoScope,omitempty"`
	SkippedOtherRepos int                  `json:"skippedOtherRepos,omitempty"`
	CodeRepoName      string               `json:"codeRepoName,omitempty"`
	CodeRepoURL       string               `json:"codeRepoUrl,omitempty"`
	CodeRepoPath      string               `json:"codeRepoPath,omitempty"`
	SpecsRepoLabel    string               `json:"specsRepoLabel,omitempty"`
	RemoteURL         string               `json:"remoteUrl,omitempty"`
	EmbeddedDir       string               `json:"embeddedDir,omitempty"`
	PinnedRef         string               `json:"pinnedRef,omitempty"`
	ResolvedCommit    string               `json:"resolvedCommit,omitempty"`
	BaseBranch        string               `json:"baseBranch,omitempty"`
	CurrentBranch     string               `json:"currentBranch,omitempty"`
	InitialSpec       string               `json:"initialSpec,omitempty"`
	HeuristicsReady   bool                 `json:"heuristicsReady"`
	UpdateAvailable   bool                 `json:"updateAvailable"`
	UpstreamLatest    string               `json:"upstreamLatest,omitempty"`
	RefDiverged       bool                 `json:"refDiverged"`
	HasBlockingDrift  bool                 `json:"hasBlockingDrift"`
	Collections       []Collection         `json:"collections"`
	OpenProposals     []drift.OpenProposal `json:"openProposals"`
	Warnings          []errs.Warning       `json:"warnings,omitempty"`
}

// Server serves the offline, read-only Spec Viewer on 127.0.0.1.
type Server struct {
	opts              Options
	runner            *gitx.Runner
	standalone        bool
	standaloneTmpDir  string
	standaloneCfg     *config.Config
	standaloneCodeCtx *gitx.RepoContext
	initialSpecPath   string

	mu             sync.Mutex
	cachedOverview *OverviewPayload
	httpSrv        *http.Server
	listener       net.Listener
}

// New validates options and preloads repository or standalone remote metadata.
func New(ctx context.Context, opts Options) (*Server, error) {
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, errs.New(errs.ErrInvalidArgument, "--port must be between 0 and 65535")
	}
	runner := opts.Runner
	if runner == nil {
		runner = gitx.NewRunner()
	}

	s := &Server{
		opts:   opts,
		runner: runner,
	}

	remoteURL := strings.TrimSpace(opts.RemoteURL)
	if remoteURL != "" {
		if err := security.ValidateRemoteURL(remoteURL); err != nil {
			return nil, err
		}
		ref := strings.TrimSpace(opts.Ref)
		if ref != "" {
			if err := security.ValidateRefArg("--ref", ref); err != nil {
				return nil, err
			}
		} else {
			ref = "HEAD"
		}
		var normRoots []string
		for _, d := range opts.Dirs {
			trimmed := strings.TrimSuffix(strings.TrimSpace(d), "/")
			if trimmed == "" || trimmed == "." {
				continue
			}
			nd, err := security.NormalizeRelativeWithin(trimmed)
			if err != nil {
				return nil, err
			}
			normRoots = append(normRoots, nd+"/**/*")
		}

		tmpDir, err := os.MkdirTemp("", "syspec-view-*")
		if err != nil {
			return nil, errs.Wrap(errs.ErrInternal, "cannot create temporary bare cache directory for viewer", err)
		}
		_, resolvedCommit, _, err := specs.EnsureRemoteCache(ctx, runner, tmpDir, remoteURL, ref, opts.ForceUnlock)
		if err != nil {
			_ = os.RemoveAll(tmpDir)
			return nil, err
		}

		filters := canon.DefaultFilterRules()
		if len(normRoots) == 0 {
			filters.Exclude = append(filters.Exclude, standaloneDefaultExcludes...)
		}

		cfg := &config.Config{
			SchemaVersion: config.CurrentSchemaVersion,
			Specs: config.SpecsConfig{
				Mode:           config.ModeRemote,
				URL:            remoteURL,
				PinnedRef:      ref,
				ResolvedCommit: resolvedCommit,
				SpecRoots:      normRoots,
				Filters:        filters,
			},
			Mappings: []config.Mapping{},
		}
		cfg.Normalize()

		s.standalone = true
		s.standaloneTmpDir = tmpDir
		s.standaloneCfg = cfg
		s.standaloneCodeCtx = &gitx.RepoContext{
			TopLevel:     tmpDir,
			GitDir:       tmpDir,
			GitCommonDir: tmpDir,
		}
	}

	// Fast startup: validate context + index specs in one batch pass (~0.3s),
	// avoiding blocking on expensive per-spec Git history heuristics before binding HTTP.
	ov, err := s.loadFastOverview(ctx, opts.Fetch)
	if err != nil {
		s.Cleanup()
		return nil, err
	}
	if strings.TrimSpace(opts.InitialSpec) != "" {
		var cands []config.SpecCandidate
		for _, col := range ov.Collections {
			for _, it := range col.Items {
				cands = append(cands, config.SpecCandidate{
					SpecPath:   it.SpecPath,
					SpecSHA256: it.CurrentSHA256,
					Kind:       it.Kind,
					LFSPointer: it.LFSPointer,
				})
			}
		}
		resolved, rErr := config.ResolveSpec(cands, opts.InitialSpec, "")
		if rErr != nil {
			s.Cleanup()
			return nil, rErr
		}
		s.initialSpecPath = resolved.SpecPath
		ov.InitialSpec = resolved.SpecPath
	}
	s.cachedOverview = ov

	return s, nil
}

// Cleanup removes any temporary directory created for standalone remote viewing.
func (s *Server) Cleanup() {
	s.mu.Lock()
	tmp := s.standaloneTmpDir
	s.standaloneTmpDir = ""
	s.mu.Unlock()
	if tmp != "" {
		_ = os.RemoveAll(tmp)
	}
}

// Handler returns the read-only HTTP handler (also directly testable with httptest).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/overview", s.handleOverview)
	mux.HandleFunc("/api/spec", s.handleSpec)
	mux.HandleFunc("/api/diff", s.handleDiff)
	return securityMiddleware(mux)
}

// Start binds strictly to 127.0.0.1 and starts serving until Shutdown or ctx cancellation.
func (s *Server) Start(ctx context.Context) (string, func(context.Context) error, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", s.opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", nil, errs.Wrap(errs.ErrInternal, "failed binding local viewer server on "+addr, err)
	}

	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	s.mu.Lock()
	s.listener = ln
	s.httpSrv = srv
	s.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	// Enrich cached overview with full Git-history heuristics in the background
	// so startup stays sub-second even on large repositories.
	if !s.standalone {
		go func() {
			if fullOv, fErr := s.loadOverview(ctx, false); fErr == nil && fullOv != nil {
				s.mu.Lock()
				s.cachedOverview = fullOv
				s.mu.Unlock()
			}
		}()
	}

	baseURL := "http://" + ln.Addr().String()
	if s.initialSpecPath != "" {
		baseURL += "#spec=" + url.QueryEscape(s.initialSpecPath)
	}

	shutdown := func(sdCtx context.Context) error {
		defer s.Cleanup()
		return srv.Shutdown(sdCtx)
	}

	go func() {
		<-ctx.Done()
		sdCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = shutdown(sdCtx)
	}()

	return baseURL, shutdown, nil
}

func securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeJSONError(w, http.StatusMethodNotAllowed, errs.New(errs.ErrReadOnlyMode, "viewer is strictly read-only"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	data, err := embeddedAssets.ReadFile("assets/index.html")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, errs.Wrap(errs.ErrInternal, "missing embedded viewer UI", err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	fetch := r.URL.Query().Get("fetch") == "1" || strings.EqualFold(r.URL.Query().Get("fetch"), "true")
	refresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")
	if !fetch && !refresh {
		s.mu.Lock()
		cached := s.cachedOverview
		s.mu.Unlock()
		if cached != nil {
			writeJSON(w, http.StatusOK, cached)
			return
		}
	}
	ov, err := s.loadOverview(r.Context(), fetch)
	if err != nil {
		writeJSONError(w, statusCodeForError(err), err)
		return
	}
	s.mu.Lock()
	s.cachedOverview = ov
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleSpec(w http.ResponseWriter, r *http.Request) {
	specPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if specPath == "" {
		writeJSONError(w, http.StatusBadRequest, errs.New(errs.ErrInvalidArgument, "missing required query parameter 'path'"))
		return
	}
	relFile := strings.TrimSpace(r.URL.Query().Get("file"))
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))

	codeCtx, cfg, err := s.resolveContext(r.Context())
	if err != nil {
		writeJSONError(w, statusCodeForError(err), err)
		return
	}

	res, err := specs.ShowSpec(r.Context(), s.runner, codeCtx, cfg, specs.ShowOptions{
		Spec:        specPath,
		File:        relFile,
		Ref:         ref,
		ForceUnlock: s.opts.ForceUnlock,
	})
	if err != nil {
		writeJSONError(w, statusCodeForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if s.standalone {
		writeJSONError(w, http.StatusBadRequest, errs.New(errs.ErrDiffBaseUnavailable, "diff is only available when viewing inside a code repository with .syspec.json"))
		return
	}
	specPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if specPath == "" {
		writeJSONError(w, http.StatusBadRequest, errs.New(errs.ErrInvalidArgument, "missing required query parameter 'path'"))
		return
	}
	fetch := r.URL.Query().Get("fetch") == "1" || strings.EqualFold(r.URL.Query().Get("fetch"), "true")

	codeCtx, cfg, err := s.resolveContext(r.Context())
	if err != nil {
		writeJSONError(w, statusCodeForError(err), err)
		return
	}

	res, err := specs.DiffSpec(r.Context(), s.runner, codeCtx, cfg, specs.DiffOptions{
		Spec:        specPath,
		Fetch:       fetch,
		Context:     3,
		ForceUnlock: s.opts.ForceUnlock,
	})
	if err != nil {
		writeJSONError(w, statusCodeForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) resolveContext(ctx context.Context) (*gitx.RepoContext, *config.Config, error) {
	if s.standalone {
		cp := *s.standaloneCfg
		return s.standaloneCodeCtx, &cp, nil
	}
	codeCtx, err := s.runner.ResolveRepoContext(ctx, s.opts.WorkDir)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, nil, err
	}
	return codeCtx, cfg, nil
}

func (s *Server) loadFastOverview(ctx context.Context, fetch bool) (*OverviewPayload, error) {
	if s.standalone {
		return s.loadOverview(ctx, fetch)
	}
	codeCtx, cfg, err := s.resolveContext(ctx)
	if err != nil {
		return nil, err
	}
	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, s.runner, codeCtx.GitCommonDir, cfg, fetch, s.opts.ForceUnlock)
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, s.runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}

	indexedByPath := make(map[string]specs.IndexedSpec, len(idxRes.Specs))
	for _, sp := range idxRes.Specs {
		indexedByPath[sp.SpecPath] = sp
	}
	mappedByPath := make(map[string]config.Mapping, len(cfg.Mappings))
	for _, m := range cfg.Mappings {
		mappedByPath[m.SpecPath] = m
	}

	currentFP := cfg.Specs.Filters.Fingerprint()
	items := make([]ViewerItem, 0, len(idxRes.Specs)+len(cfg.Mappings))
	hasBlocking := idxRes.RefDiverged

	for _, m := range cfg.Mappings {
		cur, exists := indexedByPath[m.SpecPath]
		status := errs.StatusAligned
		curSHA := ""
		kind := m.Kind
		var signals []string
		var building *config.BuildingInfo
		if !exists {
			status = errs.StatusSpecRemoved
		} else {
			curSHA = cur.SpecSHA256
			kind = cur.Kind
			filterChanged := m.FilterFingerprint != "" && m.FilterFingerprint != currentFP
			if m.Status == config.MappingStatusBuilding && m.Building != nil {
				bCopy := *m.Building
				building = &bCopy
				status = errs.StatusBuilding
				targetSHA := m.Building.TargetSpecSHA256
				if targetSHA == "" {
					targetSHA = m.SpecSHA256
				}
				if targetSHA != "" && cur.SpecSHA256 != targetSHA {
					signals = append(signals, errs.StatusSpecDrift)
				}
			} else if m.CommitSHA == "" {
				status = errs.StatusUnknown
			} else if filterChanged {
				status = errs.StatusFilterChanged
			} else if cur.SpecSHA256 != m.SpecSHA256 {
				status = errs.StatusSpecDrift
			}
		}
		if errs.IsBlockingDriftStatus(status) {
			hasBlocking = true
		}
		items = append(items, ViewerItem{
			SpecPath:       m.SpecPath,
			Kind:           kind,
			Status:         status,
			Branch:         m.Branch,
			CommitSHA:      m.CommitSHA,
			MarkedAt:       m.MarkedAt,
			TargetRepos:    cur.TargetRepos,
			ExpectedSHA256: m.SpecSHA256,
			CurrentSHA256:  curSHA,
			Signals:        signals,
			Building:       building,
			LFSPointer:     m.LFSPointer,
			Files:          m.Files,
			WatchedFiles:   m.WatchedFiles,
			History:        m.History,
		})
	}
	effectiveRepoScope := strings.ToLower(strings.TrimSpace(cfg.RepoScope))
	if effectiveRepoScope == "" {
		effectiveRepoScope = config.RepoScopeAll
	}
	codeRepoURL, _ := specs.CanonicalRepoURL(s.runner.OriginURL(ctx, codeCtx.TopLevel))
	skippedOtherRepos := 0

	for _, sp := range idxRes.Specs {
		if _, mapped := mappedByPath[sp.SpecPath]; mapped {
			continue
		}
		if effectiveRepoScope == config.RepoScopeThisRepo && codeRepoURL != "" && len(sp.TargetRepos) > 0 && !containsRepoURL(sp.TargetRepos, codeRepoURL) {
			skippedOtherRepos++
			continue
		}
		items = append(items, ViewerItem{
			SpecPath:      sp.SpecPath,
			Kind:          sp.Kind,
			Status:        errs.StatusUnknown,
			TargetRepos:   sp.TargetRepos,
			CurrentSHA256: sp.SpecSHA256,
			LFSPointer:    sp.IsLFSPointer,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SpecPath < items[j].SpecPath })

	return &OverviewPayload{
		Standalone:        false,
		Mode:              cfg.Specs.Mode,
		RepoScope:         effectiveRepoScope,
		SkippedOtherRepos: skippedOtherRepos,
		CodeRepoName:      filepath.Base(codeCtx.TopLevel),
		CodeRepoURL:       codeRepoURL,
		CodeRepoPath:      codeCtx.TopLevel,
		SpecsRepoLabel:    formatSpecsRepoLabel(cfg),
		RemoteURL:         cfg.Specs.URL,
		EmbeddedDir:       cfg.Specs.EmbeddedDir,
		PinnedRef:         cfg.Specs.PinnedRef,
		ResolvedCommit:    idxRes.ResolvedCommit,
		BaseBranch:        cfg.BaseBranch,
		CurrentBranch:     codeCtx.HeadBranch,
		InitialSpec:       s.initialSpecPath,
		HeuristicsReady:   false,
		UpdateAvailable:   idxRes.UpdateAvailable,
		UpstreamLatest:    idxRes.UpstreamLatest,
		RefDiverged:       idxRes.RefDiverged,
		HasBlockingDrift:  hasBlocking,
		Collections: []Collection{
			{ID: "specs", Label: "Specifications", Items: items},
		},
		OpenProposals: []drift.OpenProposal{},
		Warnings:      idxRes.Warnings,
	}, nil
}

func (s *Server) loadOverview(ctx context.Context, fetch bool) (*OverviewPayload, error) {
	if s.standalone {
		if fetch {
			_, latest, _, err := specs.EnsureRemoteCache(ctx, s.runner, s.standaloneTmpDir, s.standaloneCfg.Specs.URL, s.standaloneCfg.Specs.PinnedRef, s.opts.ForceUnlock)
			if err != nil {
				return nil, err
			}
			s.mu.Lock()
			s.standaloneCfg.Specs.ResolvedCommit = latest
			s.mu.Unlock()
		}
		s.mu.Lock()
		cfgCopy := *s.standaloneCfg
		s.mu.Unlock()

		idxRes, err := specs.IndexRemote(ctx, s.runner, s.standaloneTmpDir, &cfgCopy, false, s.opts.ForceUnlock)
		if err != nil {
			return nil, err
		}
		items := make([]ViewerItem, 0, len(idxRes.Specs))
		for _, sp := range idxRes.Specs {
			items = append(items, ViewerItem{
				SpecPath:      sp.SpecPath,
				Kind:          sp.Kind,
				Status:        "BROWSE",
				TargetRepos:   sp.TargetRepos,
				CurrentSHA256: sp.SpecSHA256,
				LFSPointer:    sp.IsLFSPointer,
			})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].SpecPath < items[j].SpecPath })
		return &OverviewPayload{
			Standalone:      true,
			Mode:            config.ModeRemote,
			SpecsRepoLabel:  formatSpecsRepoLabel(&cfgCopy),
			RemoteURL:       cfgCopy.Specs.URL,
			PinnedRef:       cfgCopy.Specs.PinnedRef,
			ResolvedCommit:  idxRes.ResolvedCommit,
			InitialSpec:     s.initialSpecPath,
			HeuristicsReady: true,
			Collections: []Collection{
				{ID: "specs", Label: "Specifications", Items: items},
			},
			OpenProposals: []drift.OpenProposal{},
			Warnings:      idxRes.Warnings,
		}, nil
	}

	codeCtx, cfg, err := s.resolveContext(ctx)
	if err != nil {
		return nil, err
	}
	var idxRes *specs.IndexResult
	if cfg.Specs.Mode == config.ModeRemote {
		idxRes, err = specs.IndexRemote(ctx, s.runner, codeCtx.GitCommonDir, cfg, fetch, s.opts.ForceUnlock)
	} else {
		idxRes, err = specs.IndexEmbedded(ctx, s.runner, codeCtx, cfg)
	}
	if err != nil {
		return nil, err
	}
	rep, err := drift.Analyze(ctx, s.runner, codeCtx, cfg, idxRes)
	if err != nil {
		return nil, err
	}

	indexedByPath := make(map[string]specs.IndexedSpec, len(idxRes.Specs))
	for _, sp := range idxRes.Specs {
		indexedByPath[sp.SpecPath] = sp
	}

	items := make([]ViewerItem, 0, len(rep.Specs))
	for _, it := range rep.Specs {
		vi := ViewerItem{
			SpecPath:         it.SpecPath,
			Kind:             it.Kind,
			Status:           it.Status,
			Branch:           it.Branch,
			CommitSHA:        it.CommitSHA,
			TargetRepos:      indexedByPath[it.SpecPath].TargetRepos,
			ExpectedSHA256:   it.ExpectedSHA256,
			CurrentSHA256:    it.CurrentSHA256,
			Signals:          it.Signals,
			Building:         it.Building,
			FromPath:         it.FromPath,
			ToPath:           it.ToPath,
			ActualCasePath:   it.ActualCasePath,
			ShiftedFiles:     it.ShiftedFiles,
			RevertingCommit:  it.RevertingCommit,
			RevertedByMethod: it.RevertedByMethod,
			LFSPointer:       it.LFSPointer,
		}
		if m := cfg.FindMappingByPath(it.SpecPath); m != nil {
			vi.MarkedAt = m.MarkedAt
			vi.Files = m.Files
			vi.WatchedFiles = m.WatchedFiles
			vi.History = m.History
		}
		items = append(items, vi)
	}

	codeRepoURL, _ := specs.CanonicalRepoURL(s.runner.OriginURL(ctx, codeCtx.TopLevel))

	return &OverviewPayload{
		Standalone:        false,
		Mode:              rep.Mode,
		RepoScope:         rep.RepoScope,
		SkippedOtherRepos: rep.SkippedOtherRepos,
		CodeRepoName:      filepath.Base(codeCtx.TopLevel),
		CodeRepoURL:       codeRepoURL,
		CodeRepoPath:      codeCtx.TopLevel,
		SpecsRepoLabel:    formatSpecsRepoLabel(cfg),
		RemoteURL:         cfg.Specs.URL,
		EmbeddedDir:       cfg.Specs.EmbeddedDir,
		PinnedRef:         rep.PinnedRef,
		ResolvedCommit:    rep.ResolvedCommit,
		BaseBranch:        cfg.BaseBranch,
		CurrentBranch:     codeCtx.HeadBranch,
		InitialSpec:       s.initialSpecPath,
		HeuristicsReady:   true,
		UpdateAvailable:   rep.UpdateAvailable,
		UpstreamLatest:    rep.UpstreamLatest,
		RefDiverged:       rep.RefDiverged,
		HasBlockingDrift:  rep.HasBlockingDrift,
		Collections: []Collection{
			{ID: "specs", Label: "Specifications", Items: items},
		},
		OpenProposals: rep.OpenProposals,
		Warnings:      rep.Warnings,
	}, nil
}

func formatSpecsRepoLabel(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	if cfg.Specs.Mode == config.ModeEmbedded {
		if d := strings.TrimSpace(cfg.Specs.EmbeddedDir); d != "" {
			return d
		}
		return ".specs"
	}
	raw := strings.TrimSpace(cfg.Specs.URL)
	if raw == "" {
		return ""
	}
	// Handle SCP-style SSH URLs like git@github.com:org/repo.git
	if !strings.Contains(raw, "://") && strings.Contains(raw, ":") && strings.Contains(raw, "@") {
		if idx := strings.IndexByte(raw, ':'); idx >= 0 && idx+1 < len(raw) {
			p := strings.TrimSuffix(strings.TrimPrefix(raw[idx+1:], "/"), ".git")
			if p != "" {
				return p
			}
		}
	}
	// Handle standard URLs like https://github.com/org/repo.git
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		p := strings.Trim(strings.TrimSuffix(u.Path, ".git"), "/")
		if p != "" {
			return p
		}
		return u.Host
	}
	// Handle local filesystem bare repo paths
	clean := strings.TrimSuffix(filepath.Base(filepath.Clean(raw)), ".git")
	if clean != "" && clean != "." {
		return clean
	}
	return raw
}

func statusCodeForError(err error) int {
	ae, ok := errs.As(err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch ae.Code {
	case errs.ErrInvalidArgument, errs.ErrPathOutOfBounds, errs.ErrCredentialsInURL, errs.ErrAmbiguousSpec, errs.ErrDiffBaseUnavailable:
		return http.StatusBadRequest
	case errs.ErrSpecNotFound, errs.ErrConfigNotFound:
		return http.StatusNotFound
	case errs.ErrReadOnlyMode:
		return http.StatusMethodNotAllowed
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, err error) {
	ae, ok := errs.As(err)
	if !ok {
		ae = errs.Wrap(errs.ErrInternal, err.Error(), err)
	}
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": ae,
	})
}

func containsRepoURL(repos []string, target string) bool {
	for _, r := range repos {
		if strings.EqualFold(r, target) {
			return true
		}
	}
	return false
}
