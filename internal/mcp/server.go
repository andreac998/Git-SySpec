package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/lock"
	"github.com/andreac998/Git-SySpec/internal/propose"
	"github.com/andreac998/Git-SySpec/internal/security"
	"github.com/andreac998/Git-SySpec/internal/specs"
)

const (
	// ProtocolVersion is the MCP JSON-RPC protocol version advertised during initialize.
	ProtocolVersion = "2024-11-05"
	maxScannerBytes = 10 * 1024 * 1024 // 10 MiB per JSON-RPC frame
)

// ServerOptions configures the built-in stdio MCP server.
type ServerOptions struct {
	RepoDir  string // Optional fixed repository confinement path (--repo)
	WorkDir  string // Fallback working directory when RepoDir is empty
	ReadOnly bool   // Disables all mutation tools when true
	Version  string // Server version string
	Runner   *gitx.Runner
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

// Server serves Model Context Protocol (MCP) JSON-RPC 2.0 over stdio using pure Go stdlib.
type Server struct {
	opts ServerOptions
}

// NewServer constructs an MCP Server instance.
func NewServer(opts ServerOptions) *Server {
	if opts.Runner == nil {
		opts.Runner = gitx.NewRunner()
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Version == "" {
		opts.Version = "1.0.1"
	}
	return &Server{opts: opts}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Serve runs the newline-delimited JSON-RPC 2.0 loop until EOF or context cancellation.
// Stdout is strictly reserved for JSON-RPC frames; diagnostics go exclusively to Stderr.
func (s *Server) Serve(ctx context.Context) error {
	scanner := bufio.NewScanner(s.opts.Stdin)
	scanner.Buffer(make([]byte, 64*1024), maxScannerBytes)
	enc := json.NewEncoder(s.opts.Stdout)
	enc.SetEscapeHTML(false)

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil && err != io.EOF {
				fmt.Fprintf(s.opts.Stderr, "git-syspec mcp: stdin read error: %v\n", err)
				return err
			}
			return nil
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		resp := s.handleLine(ctx, []byte(line))
		if resp != nil {
			if err := enc.Encode(resp); err != nil {
				fmt.Fprintf(s.opts.Stderr, "git-syspec mcp: stdout write error: %v\n", err)
				return err
			}
		}
	}
}

func (s *Server) handleLine(ctx context.Context, raw []byte) (resp *rpcResponse) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(s.opts.Stderr, "git-syspec mcp: recovered panic: %v\n", r)
			resp = &rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32603, Message: fmt.Sprintf("internal error: %v", r)},
			}
		}
	}()

	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
		}
	}
	if req.Method == "" {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32600, Message: "invalid request: missing method"},
		}
	}

	// JSON-RPC notifications (no ID) produce no response
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	var result any
	var rpcErr *rpcError

	switch req.Method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "git-syspec",
				"version": s.opts.Version,
			},
		}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		result = map[string]any{}
	case "tools/list":
		result = map[string]any{"tools": s.listTools()}
	case "tools/call":
		result, rpcErr = s.callTool(ctx, req.Params)
	case "resources/list":
		result, rpcErr = s.listResources(ctx)
	case "resources/read":
		result, rpcErr = s.readResource(ctx, req.Params)
	case "prompts/list":
		result = map[string]any{"prompts": listPrompts()}
	case "prompts/get":
		result, rpcErr = getPrompt(req.Params)
	default:
		rpcErr = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}

	if isNotification {
		return nil
	}
	if rpcErr != nil {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
	}
	return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func (s *Server) resolveTargetRepo(requested string) (string, error) {
	req := strings.TrimSpace(requested)
	if s.opts.RepoDir != "" {
		baseAbs, err := filepath.Abs(s.opts.RepoDir)
		if err != nil {
			return "", errs.Wrap(errs.ErrInternal, "cannot resolve --repo path", err)
		}
		if req == "" {
			return baseAbs, nil
		}
		reqAbs, err := filepath.Abs(req)
		if err != nil {
			return "", errs.New(errs.ErrPathOutOfBounds, "invalid repo path: "+req)
		}
		rel, rErr := filepath.Rel(baseAbs, reqAbs)
		if rErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errs.New(errs.ErrPathOutOfBounds, "requested repo "+req+" is outside confined --repo boundary")
		}
		return reqAbs, nil
	}
	if req != "" {
		if err := security.ValidateSafeArg("repo", req); err != nil {
			return "", err
		}
		return req, nil
	}
	if s.opts.WorkDir != "" {
		return s.opts.WorkDir, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", errs.Wrap(errs.ErrInternal, "cannot determine working directory", err)
	}
	return wd, nil
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

func (s *Server) listTools() []toolDefinition {
	roAnnot := map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	roNetAnnot := map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": true}
	mutAnnot := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	mutNetAnnot := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}

	tools := []toolDefinition{
		{
			Name:        "syspec_drift",
			Description: "Detect specification status (ALIGNED, UNKNOWN, BUILDING, SPEC_DRIFT), open proposals, and repository anomalies.",
			Annotations: roNetAnnot,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"fetch":            map[string]any{"type": "boolean", "description": "Fetch remote specs cache without mutating resolvedCommit"},
					"strictHeuristics": map[string]any{"type": "boolean", "description": "Treat CODE_SHIFTED and REVERTED_COMMIT as blocking"},
					"failOnUnknown":    map[string]any{"type": "boolean", "description": "Treat UNKNOWN specs as blocking"},
					"thisRepo":         map[string]any{"type": "boolean", "description": "Skip unmapped specs whose targetRepos frontmatter targets only other repositories"},
					"allRepos":         map[string]any{"type": "boolean", "description": "Include specs targeting other repositories even if .syspec.json sets repoScope='this-repo'"},
					"branch":           map[string]any{"type": "string", "description": "Optional display filter matching implementation or building branch"},
					"status":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional status display filter"},
					"specs":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional spec path, short name, or SHA prefix filters"},
					"repo":             map[string]any{"type": "string", "description": "Optional code repository directory"},
				},
			},
		},
		{
			Name:        "syspec_show",
			Description: "Read canonical specification text content or directory manifest zero-checkout.",
			Annotations: roAnnot,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"spec"},
				"properties": map[string]any{
					"spec":     map[string]any{"type": "string", "description": "Canonical spec path, unique short name, or SHA-256 prefix"},
					"file":     map[string]any{"type": "string", "description": "Optional relative file path inside a directory specification"},
					"ref":      map[string]any{"type": "string", "description": "Optional specs-repo commit or ref"},
					"maxBytes": map[string]any{"type": "integer", "description": "Maximum content bytes (default 1048576)"},
					"repo":     map[string]any{"type": "string", "description": "Optional code repository directory"},
				},
			},
		},
		{
			Name:        "syspec_diff",
			Description: "Compute unified diff for all drifted specs (when spec is omitted) or a specific specification.",
			Annotations: roNetAnnot,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"spec":    map[string]any{"type": "string", "description": "Optional canonical spec path, short name, or SHA-256 prefix (omit to diff all drifted specs)"},
					"fetch":   map[string]any{"type": "boolean", "description": "Fetch remote specs and diff against upstream latest"},
					"context": map[string]any{"type": "integer", "description": "Unified diff context lines (default 3)"},
					"repo":    map[string]any{"type": "string", "description": "Optional code repository directory"},
				},
			},
		},
		{
			Name:        "syspec_doctor",
			Description: "Run non-destructive environment and repository health diagnostics.",
			Annotations: roNetAnnot,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"network": map[string]any{"type": "boolean", "description": "Probe remote specs repository connectivity"},
					"repo":    map[string]any{"type": "string", "description": "Optional code repository directory"},
				},
			},
		},
	}

	if !s.opts.ReadOnly {
		tools = append(tools,
			toolDefinition{
				Name:        "syspec_start",
				Description: "Mark a specification as BUILDING (auto-commits .syspec.json by default) or release with cancel=true.",
				Annotations: mutAnnot,
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"spec"},
					"properties": map[string]any{
						"spec":         map[string]any{"type": "string"},
						"assignee":     map[string]any{"type": "string"},
						"branch":       map[string]any{"type": "string"},
						"note":         map[string]any{"type": "string"},
						"force":        map[string]any{"type": "boolean"},
						"cancel":       map[string]any{"type": "boolean"},
						"stage":        map[string]any{"type": "boolean", "description": "Stage .syspec.json without committing"},
						"noCommit":     map[string]any{"type": "boolean", "description": "Save .syspec.json without creating a commit"},
						"commitConfig": map[string]any{"type": "boolean", "description": "Legacy alias (auto-commit is enabled by default)"},
						"repo":         map[string]any{"type": "string"},
					},
				},
			},
			toolDefinition{
				Name:        "syspec_mark",
				Description: "Bind a spec (or active BUILDING specs when spec is omitted) to a reachable code commit, or remove obsolete mappings with remove/removeMissing, and auto-commit .syspec.json.",
				Annotations: mutAnnot,
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"spec":          map[string]any{"type": "string", "description": "Optional spec path/short name (omit to mark active BUILDING specs on current branch)"},
						"remove":        map[string]any{"type": "boolean", "description": "Remove the specified spec mapping from .syspec.json"},
						"removeMissing": map[string]any{"type": "boolean", "description": "Remove all mappings whose specs no longer exist (SPEC_REMOVED)"},
						"commit":        map[string]any{"type": "string", "description": "Code commit SHA or ref reachable from HEAD (defaults to latest code commit)"},
						"branch":        map[string]any{"type": "string", "description": "Optional implementation branch name (defaults to current Git branch)"},
						"files":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"filesMode":     map[string]any{"type": "string", "enum": []string{"merge", "replace"}},
						"watch":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"sharedFiles":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"stage":         map[string]any{"type": "boolean", "description": "Stage .syspec.json without committing"},
						"noCommit":      map[string]any{"type": "boolean", "description": "Save .syspec.json without creating a commit"},
						"commitConfig":  map[string]any{"type": "boolean", "description": "Legacy alias (auto-commit is enabled by default)"},
						"repo":          map[string]any{"type": "string"},
					},
				},
			},
			toolDefinition{
				Name:        "syspec_propose",
				Description: "Prepare an isolated specification update proposal branch and patch (createPr implies push).",
				Annotations: mutNetAnnot,
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"spec"},
					"properties": map[string]any{
						"spec":     map[string]any{"type": "string"},
						"new":      map[string]any{"type": "boolean"},
						"content":  map[string]any{"type": "string", "description": "Full proposed specification text content"},
						"repos":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional canonical target repository URLs injected into YAML frontmatter on new=true"},
						"thisRepo": map[string]any{"type": "boolean", "description": "Auto-inject the current code repository origin URL into YAML frontmatter on new=true"},
						"allRepos": map[string]any{"type": "boolean", "description": "Opt out of automatic this-repo frontmatter injection on new=true"},
						"message":  map[string]any{"type": "string"},
						"title":    map[string]any{"type": "string"},
						"body":     map[string]any{"type": "string"},
						"baseSha":  map[string]any{"type": "string"},
						"push":     map[string]any{"type": "boolean"},
						"createPr": map[string]any{"type": "boolean", "description": "Push branch and create/update a PR/MR"},
						"fetch":    map[string]any{"type": "boolean"},
						"repo":     map[string]any{"type": "string"},
					},
				},
			},
			toolDefinition{
				Name:        "syspec_sync",
				Description: "Fetch and advance specs.resolvedCommit in .syspec.json (auto-prunes merged proposals and auto-commits .syspec.json by default).",
				Annotations: mutNetAnnot,
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"ref":           map[string]any{"type": "string"},
						"stage":         map[string]any{"type": "boolean", "description": "Stage .syspec.json without committing"},
						"noCommit":      map[string]any{"type": "boolean", "description": "Save .syspec.json without creating a commit"},
						"commitConfig":  map[string]any{"type": "boolean", "description": "Legacy alias (auto-commit is enabled by default)"},
						"noPrune":       map[string]any{"type": "boolean", "description": "Keep merged local proposal artifacts"},
						"prune":         map[string]any{"type": "boolean", "description": "Legacy alias (merged proposals are pruned by default)"},
						"allowDiverged": map[string]any{"type": "boolean"},
						"repo":          map[string]any{"type": "string"},
					},
				},
			},
		)
	}
	return tools
}

type callToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) callTool(ctx context.Context, rawParams json.RawMessage) (any, *rpcError) {
	var p callToolParams
	if err := json.Unmarshal(rawParams, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid tools/call params: " + err.Error()}
	}
	if len(p.Arguments) == 0 {
		p.Arguments = []byte("{}")
	}

	isMutation := p.Name == "syspec_mark" || p.Name == "syspec_propose" || p.Name == "syspec_sync" || p.Name == "syspec_start"
	if isMutation && s.opts.ReadOnly {
		return toolErrorResult(errs.New(errs.ErrReadOnlyMode, "tool "+p.Name+" is disabled because server is running with --read-only")), nil
	}

	switch p.Name {
	case "syspec_drift":
		var args struct {
			Fetch            bool     `json:"fetch"`
			StrictHeuristics bool     `json:"strictHeuristics"`
			FailOnUnknown    bool     `json:"failOnUnknown"`
			ThisRepo         bool     `json:"thisRepo"`
			AllRepos         bool     `json:"allRepos"`
			Branch           string   `json:"branch"`
			Status           []string `json:"status"`
			Specs            []string `json:"specs"`
			Repo             string   `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		if args.ThisRepo && args.AllRepos {
			return toolErrorResult(errs.New(errs.ErrInvalidArgument, "thisRepo and allRepos are mutually exclusive")), nil
		}
		repoScope := ""
		if args.ThisRepo {
			repoScope = config.RepoScopeThisRepo
		} else if args.AllRepos {
			repoScope = config.RepoScopeAll
		}
		for i, st := range args.Status {
			up := strings.ToUpper(strings.TrimSpace(st))
			if !errs.IsValidDriftStatus(up) {
				return toolErrorResult(errs.New(errs.ErrInvalidArgument, "invalid status filter: "+st)), nil
			}
			args.Status[i] = up
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		cfg, err := config.Load(codeCtx.TopLevel)
		if err != nil {
			return toolErrorResult(err), nil
		}
		var idxRes *specs.IndexResult
		if cfg.Specs.Mode == config.ModeRemote {
			idxRes, err = specs.IndexRemote(ctx, s.opts.Runner, codeCtx.GitCommonDir, cfg, args.Fetch, false)
		} else {
			idxRes, err = specs.IndexEmbedded(ctx, s.opts.Runner, codeCtx, cfg)
		}
		if err != nil {
			return toolErrorResult(err), nil
		}
		rep, err := drift.Analyze(ctx, s.opts.Runner, codeCtx, cfg, idxRes, drift.AnalyzeOptions{
			StrictHeuristics: args.StrictHeuristics,
			FailOnUnknown:    args.FailOnUnknown,
			StatusFilter:     args.Status,
			SpecFilters:      args.Specs,
			RepoScope:        repoScope,
			BranchFilter:     args.Branch,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(map[string]any{
			"report":   rep,
			"warnings": rep.Warnings,
		}), nil

	case "syspec_show":
		var args struct {
			Spec     string `json:"spec"`
			File     string `json:"file"`
			Ref      string `json:"ref"`
			MaxBytes int64  `json:"maxBytes"`
			Repo     string `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		cfg, err := config.Load(codeCtx.TopLevel)
		if err != nil {
			return toolErrorResult(err), nil
		}
		res, err := specs.ShowSpec(ctx, s.opts.Runner, codeCtx, cfg, specs.ShowOptions{
			Spec:     args.Spec,
			File:     args.File,
			Ref:      args.Ref,
			MaxBytes: args.MaxBytes,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "syspec_diff":
		var args struct {
			Spec    string `json:"spec"`
			Fetch   bool   `json:"fetch"`
			Context int    `json:"context"`
			Repo    string `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		cfg, err := config.Load(codeCtx.TopLevel)
		if err != nil {
			return toolErrorResult(err), nil
		}
		if strings.TrimSpace(args.Spec) == "" {
			res, dErr := specs.DiffAllDrifted(ctx, s.opts.Runner, codeCtx, cfg, specs.DiffOptions{
				Fetch:   args.Fetch,
				Context: args.Context,
			})
			if dErr != nil {
				return toolErrorResult(dErr), nil
			}
			return toolJSONResult(res), nil
		}
		res, err := specs.DiffSpec(ctx, s.opts.Runner, codeCtx, cfg, specs.DiffOptions{
			Spec:    args.Spec,
			Fetch:   args.Fetch,
			Context: args.Context,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "syspec_doctor":
		var args struct {
			Network bool   `json:"network"`
			Repo    string `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		rep := drift.RunDoctor(ctx, s.opts.Runner, repoDir, drift.DoctorOptions{Network: args.Network})
		return toolJSONResult(rep), nil

	case "syspec_start":
		var args struct {
			Spec         string `json:"spec"`
			Assignee     string `json:"assignee"`
			Branch       string `json:"branch"`
			Note         string `json:"note"`
			Force        bool   `json:"force"`
			Cancel       bool   `json:"cancel"`
			Stage        bool   `json:"stage"`
			NoCommit     bool   `json:"noCommit"`
			CommitConfig bool   `json:"commitConfig"`
			Repo         string `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		if args.CommitConfig && (args.NoCommit || args.Stage) {
			return toolErrorResult(errs.New(errs.ErrInvalidArgument, "commitConfig cannot be combined with noCommit or stage")), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		commitCfg := !args.NoCommit && !args.Stage && (!codeCtx.UnbornHead || args.CommitConfig)
		res, err := drift.StartSpec(ctx, s.opts.Runner, codeCtx, drift.StartOptions{
			Spec:         args.Spec,
			Assignee:     args.Assignee,
			Branch:       args.Branch,
			Note:         args.Note,
			Force:        args.Force,
			Cancel:       args.Cancel,
			Stage:        args.Stage,
			CommitConfig: commitCfg,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "syspec_mark":
		var args struct {
			Spec          string   `json:"spec"`
			Remove        bool     `json:"remove"`
			RemoveMissing bool     `json:"removeMissing"`
			Commit        string   `json:"commit"`
			Branch        string   `json:"branch"`
			Files         []string `json:"files"`
			FilesMode     string   `json:"filesMode"`
			Watch         []string `json:"watch"`
			SharedFiles   []string `json:"sharedFiles"`
			Stage         bool     `json:"stage"`
			NoCommit      bool     `json:"noCommit"`
			CommitConfig  bool     `json:"commitConfig"`
			Repo          string   `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		if args.CommitConfig && (args.NoCommit || args.Stage) {
			return toolErrorResult(errs.New(errs.ErrInvalidArgument, "commitConfig cannot be combined with noCommit or stage")), nil
		}
		if args.Remove || args.RemoveMissing {
			if args.Commit != "" || args.Branch != "" || len(args.Files) > 0 || strings.TrimSpace(args.FilesMode) != "" || len(args.Watch) > 0 || len(args.SharedFiles) > 0 {
				return toolErrorResult(errs.New(errs.ErrInvalidArgument, "remove/removeMissing cannot be combined with commit, branch, files, filesMode, watch, or sharedFiles")), nil
			}
			if !args.RemoveMissing && strings.TrimSpace(args.Spec) == "" {
				return toolErrorResult(errs.New(errs.ErrInvalidArgument, "remove requires spec (or set removeMissing=true)")), nil
			}
			repoDir, err := s.resolveTargetRepo(args.Repo)
			if err != nil {
				return toolErrorResult(err), nil
			}
			codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
			if err != nil {
				return toolErrorResult(err), nil
			}
			commitCfg := !args.NoCommit && !args.Stage && (!codeCtx.UnbornHead || args.CommitConfig)
			var specList []string
			if strings.TrimSpace(args.Spec) != "" {
				specList = []string{strings.TrimSpace(args.Spec)}
			}
			res, uErr := drift.UnmarkSpecs(ctx, s.opts.Runner, codeCtx, drift.UnmarkOptions{
				Specs:         specList,
				RemoveMissing: args.RemoveMissing,
				Stage:         args.Stage,
				CommitConfig:  commitCfg,
			})
			if uErr != nil {
				return toolErrorResult(uErr), nil
			}
			return toolJSONResult(res), nil
		}
		if strings.TrimSpace(args.FilesMode) == "" {
			args.FilesMode = "merge" // Safe agentic default per Spec 16 §3.1
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		commitCfg := !args.NoCommit && !args.Stage
		if strings.TrimSpace(args.Spec) == "" {
			res, mErr := drift.MarkSpecsBatch(ctx, s.opts.Runner, codeCtx, drift.BatchMarkOptions{
				Commit:       args.Commit,
				Branch:       args.Branch,
				Files:        args.Files,
				FilesMode:    args.FilesMode,
				Watch:        args.Watch,
				SharedFiles:  args.SharedFiles,
				Stage:        args.Stage,
				CommitConfig: commitCfg,
			})
			if mErr != nil {
				return toolErrorResult(mErr), nil
			}
			return toolJSONResult(res), nil
		}
		res, err := drift.MarkSpec(ctx, s.opts.Runner, codeCtx, drift.MarkOptions{
			Spec:         args.Spec,
			Commit:       args.Commit,
			Branch:       args.Branch,
			Files:        args.Files,
			FilesMode:    args.FilesMode,
			Watch:        args.Watch,
			SharedFiles:  args.SharedFiles,
			Stage:        args.Stage,
			CommitConfig: commitCfg,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "syspec_propose":
		var args struct {
			Spec     string   `json:"spec"`
			New      bool     `json:"new"`
			Content  string   `json:"content"`
			Repos    []string `json:"repos"`
			ThisRepo bool     `json:"thisRepo"`
			AllRepos bool     `json:"allRepos"`
			Message  string   `json:"message"`
			Title    string   `json:"title"`
			Body     string   `json:"body"`
			BaseSHA  string   `json:"baseSha"`
			Push     bool     `json:"push"`
			CreatePR bool     `json:"createPr"`
			Fetch    bool     `json:"fetch"`
			Repo     string   `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		fl, err := lock.Acquire(filepath.Join(codeCtx.GitDir, "syspec.lock"), "mcp-propose", false, lock.DefaultTTL)
		if err != nil {
			return toolErrorResult(err), nil
		}
		defer fl.Release()
		cfg, err := config.Load(codeCtx.TopLevel)
		if err != nil {
			return toolErrorResult(err), nil
		}
		res, err := propose.Run(ctx, s.opts.Runner, codeCtx, cfg, propose.Options{
			SpecQuery:   args.Spec,
			NewSpec:     args.New,
			Content:     args.Content,
			TargetRepos: args.Repos,
			ThisRepo:    args.ThisRepo,
			AllRepos:    args.AllRepos,
			Message:     args.Message,
			Title:       args.Title,
			Body:        args.Body,
			BaseSHA:     args.BaseSHA,
			Push:        args.Push,
			CreatePR:    args.CreatePR,
			Fetch:       args.Fetch,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "syspec_sync":
		var args struct {
			Ref           string `json:"ref"`
			Stage         bool   `json:"stage"`
			NoCommit      bool   `json:"noCommit"`
			CommitConfig  bool   `json:"commitConfig"`
			Prune         bool   `json:"prune"`
			NoPrune       bool   `json:"noPrune"`
			AllowDiverged bool   `json:"allowDiverged"`
			Repo          string `json:"repo"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolErrorResult(errs.Wrap(errs.ErrInvalidArgument, "invalid arguments", err)), nil
		}
		if args.CommitConfig && (args.NoCommit || args.Stage) {
			return toolErrorResult(errs.New(errs.ErrInvalidArgument, "commitConfig cannot be combined with noCommit or stage")), nil
		}
		if args.Prune && args.NoPrune {
			return toolErrorResult(errs.New(errs.ErrInvalidArgument, "prune and noPrune are mutually exclusive")), nil
		}
		repoDir, err := s.resolveTargetRepo(args.Repo)
		if err != nil {
			return toolErrorResult(err), nil
		}
		codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
		if err != nil {
			return toolErrorResult(err), nil
		}
		commitCfg := !args.NoCommit && !args.Stage && (!codeCtx.UnbornHead || args.CommitConfig)
		res, err := drift.SyncSpecs(ctx, s.opts.Runner, codeCtx, drift.SyncOptions{
			Ref:           args.Ref,
			Stage:         args.Stage,
			CommitConfig:  commitCfg,
			Prune:         !args.NoPrune,
			AllowDiverged: args.AllowDiverged,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	default:
		return nil, &rpcError{Code: -32602, Message: "unknown tool: " + p.Name}
	}
}

func (s *Server) listResources(ctx context.Context) (any, *rpcError) {
	resources := []map[string]any{
		{
			"uri":         "syspec://config",
			"name":        ".syspec.json configuration",
			"description": "Normalized repository-local git-syspec configuration",
			"mimeType":    "application/json",
		},
		{
			"uri":         "syspec://specs",
			"name":        "Indexed specifications",
			"description": "List of indexed canonical specifications with SHA-256 and drift status",
			"mimeType":    "application/json",
		},
	}

	if repoDir, err := s.resolveTargetRepo(""); err == nil {
		if codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir); err == nil {
			if cfg, err := config.Load(codeCtx.TopLevel); err == nil {
				var idxRes *specs.IndexResult
				if cfg.Specs.Mode == config.ModeRemote {
					idxRes, err = specs.IndexRemote(ctx, s.opts.Runner, codeCtx.GitCommonDir, cfg, false, false)
				} else {
					idxRes, err = specs.IndexEmbedded(ctx, s.opts.Runner, codeCtx, cfg)
				}
				if err == nil && idxRes != nil {
					for _, sp := range idxRes.Specs {
						mime := "text/plain"
						if strings.HasSuffix(strings.ToLower(sp.SpecPath), ".md") {
							mime = "text/markdown"
						}
						resources = append(resources, map[string]any{
							"uri":      "syspec://spec/" + sp.SpecPath,
							"name":     sp.SpecPath,
							"mimeType": mime,
						})
					}
				}
			}
		}
	}

	return map[string]any{"resources": resources}, nil
}

func (s *Server) readResource(ctx context.Context, rawParams json.RawMessage) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rawParams, &p); err != nil || strings.TrimSpace(p.URI) == "" {
		return nil, &rpcError{Code: -32602, Message: "resources/read requires uri"}
	}

	repoDir, err := s.resolveTargetRepo("")
	if err != nil {
		return nil, domainRPCError(err)
	}
	codeCtx, err := s.opts.Runner.ResolveRepoContext(ctx, repoDir)
	if err != nil {
		return nil, domainRPCError(err)
	}
	cfg, err := config.Load(codeCtx.TopLevel)
	if err != nil {
		return nil, domainRPCError(err)
	}

	switch {
	case p.URI == "syspec://config":
		b, _ := json.MarshalIndent(cfg, "", "  ")
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "application/json",
				"text":     string(b),
			}},
		}, nil

	case p.URI == "syspec://specs":
		var idxRes *specs.IndexResult
		if cfg.Specs.Mode == config.ModeRemote {
			idxRes, err = specs.IndexRemote(ctx, s.opts.Runner, codeCtx.GitCommonDir, cfg, false, false)
		} else {
			idxRes, err = specs.IndexEmbedded(ctx, s.opts.Runner, codeCtx, cfg)
		}
		if err != nil {
			return nil, domainRPCError(err)
		}
		rep, err := drift.Analyze(ctx, s.opts.Runner, codeCtx, cfg, idxRes)
		if err != nil {
			return nil, domainRPCError(err)
		}
		b, _ := json.MarshalIndent(rep.Specs, "", "  ")
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "application/json",
				"text":     string(b),
			}},
		}, nil

	case strings.HasPrefix(p.URI, "syspec://spec/"):
		rawSpec := strings.TrimPrefix(p.URI, "syspec://spec/")
		if _, pErr := security.NormalizeRelativeWithin(strings.TrimSuffix(rawSpec, "/")); pErr != nil {
			return nil, domainRPCError(pErr)
		}
		shown, err := specs.ShowSpec(ctx, s.opts.Runner, codeCtx, cfg, specs.ShowOptions{Spec: rawSpec})
		if err != nil {
			return nil, domainRPCError(err)
		}
		mime := "text/plain"
		text := shown.Content
		if shown.Kind == config.SpecKindDir || shown.IsBinary || shown.Truncated {
			mime = "application/json"
			b, _ := json.MarshalIndent(shown, "", "  ")
			text = string(b)
		} else if strings.HasSuffix(strings.ToLower(shown.SpecPath), ".md") {
			mime = "text/markdown"
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": mime,
				"text":     text,
			}},
		}, nil

	default:
		return nil, &rpcError{Code: -32602, Message: "unknown resource URI: " + p.URI}
	}
}

func listPrompts() []map[string]any {
	return []map[string]any{
		{
			"name":        "align-spec-drift",
			"description": "Guided workflow to inspect drift, implement updates, commit code, mark aligned, and commit .syspec.json separately.",
			"arguments": []map[string]any{
				{"name": "spec", "description": "Optional target specification path", "required": false},
			},
		},
		{
			"name":        "propose-spec-change",
			"description": "Guided workflow to check openProposals (anti-loop) and request human confirmation before proposing a spec change.",
			"arguments": []map[string]any{
				{"name": "spec", "description": "Target specification path", "required": true},
			},
		},
	}
}

func getPrompt(rawParams json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid prompts/get params"}
	}
	specRef := p.Arguments["spec"]
	if specRef == "" {
		specRef = "<specPath>"
	}
	switch p.Name {
	case "align-spec-drift":
		return map[string]any{
			"description": "Align code with specification drift using git-syspec MCP tools.",
			"messages": []map[string]any{{
				"role": "user",
				"content": map[string]any{
					"type": "text",
					"text": fmt.Sprintf(
						"1. Call syspec_drift to inspect all specifications (respect any BUILDING spec owned by another team member).\n"+
							"2. Call syspec_diff and syspec_show for %s.\n"+
							"3. Implement and test the required code changes.\n"+
							"4. Commit code changes first (never amend a marked commit).\n"+
							"5. Call syspec_mark with spec=%q (defaults to latest code commit, filesMode='merge', and auto-commits .syspec.json separately).",
						specRef, specRef,
					),
				},
			}},
		}, nil
	case "propose-spec-change":
		return map[string]any{
			"description": "Propose a specification change safely with cross-session anti-loop checks.",
			"messages": []map[string]any{{
				"role": "user",
				"content": map[string]any{
					"type": "text",
					"text": fmt.Sprintf(
						"1. Call syspec_drift first and verify %s does not already have an entry in openProposals.\n"+
							"2. Read the current specification with syspec_show.\n"+
							"3. Ask the developer for explicit confirmation before calling syspec_propose (especially before enabling push=true or createPr=true).\n"+
							"4. After the spec PR is merged upstream, call syspec_sync (automatically prunes merged local proposals and commits .syspec.json).",
						specRef,
					),
				},
			}},
		}, nil
	default:
		return nil, &rpcError{Code: -32602, Message: "unknown prompt: " + p.Name}
	}
}

func toolJSONResult(v any) map[string]any {
	b, _ := json.MarshalIndent(v, "", "  ")
	return map[string]any{
		"content": []map[string]any{{
			"type": "text",
			"text": string(b),
		}},
		"isError": false,
	}
}

func toolErrorResult(err error) map[string]any {
	payload := map[string]any{
		"code":    errs.ErrInternal,
		"message": err.Error(),
	}
	if ae, ok := errs.As(err); ok {
		payload["code"] = ae.Code
		payload["message"] = ae.Message
		if len(ae.Details) > 0 {
			payload["details"] = ae.Details
		}
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{
		"content": []map[string]any{{
			"type": "text",
			"text": string(b),
		}},
		"isError": true,
	}
}

func domainRPCError(err error) *rpcError {
	if ae, ok := errs.As(err); ok {
		return &rpcError{Code: -32000, Message: ae.Code + ": " + ae.Message, Data: ae.Details}
	}
	return &rpcError{Code: -32603, Message: err.Error()}
}
