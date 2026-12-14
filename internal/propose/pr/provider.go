package pr

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
)

// Request holds all parameters required to open or update a PR/MR on a Git host.
type Request struct {
	RemoteURL  string
	RepoSlug   string // e.g. "owner/repo"
	Host       string // e.g. "github.com"
	Branch     string
	BaseBranch string
	Title      string
	Body       string
	Timeout    time.Duration
}

// Response reports the outcome of PR/MR creation or update.
type Response struct {
	Created   bool   `json:"created"`
	Updated   bool   `json:"updated"`
	URL       string `json:"url,omitempty"`
	Number    int    `json:"number,omitempty"`
	Provider  string `json:"provider,omitempty"`
	ManualURL string `json:"manualUrl,omitempty"`
}

// Provider abstracts Pull/Merge Request automation for a Git hosting platform.
type Provider interface {
	Name() string
	Matches(host string) bool
	Available() bool
	ManualCompareURL(req Request) string
	CreateOrUpdate(ctx context.Context, req Request) (Response, error)
}

var scpHostPathRe = regexp.MustCompile(`^[^@\s:/]+@([^:\s/]+):(.+)$`)

// ParseRemoteHostAndSlug extracts (host, owner/repo) from HTTPS, SSH, or SCP-style remote URLs.
func ParseRemoteHostAndSlug(remoteURL string) (string, string, bool) {
	raw := strings.TrimSpace(remoteURL)
	if raw == "" {
		return "", "", false
	}

	var host, p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", "", false
		}
		host = strings.ToLower(u.Hostname())
		p = strings.TrimPrefix(u.Path, "/")
	} else if m := scpHostPathRe.FindStringSubmatch(raw); m != nil {
		host = strings.ToLower(m[1])
		p = strings.TrimPrefix(m[2], "/")
	} else {
		return "", "", false
	}

	p = strings.TrimSuffix(p, ".git")
	p = strings.TrimSuffix(p, "/")
	parts := strings.Split(p, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return host, "", false
	}
	return host, strings.Join(parts, "/"), true
}

// ResolveBaseBranch determines the target remote branch name for PR creation,
// falling back from pinnedRef (which may be a tag or commit SHA) to origin/HEAD, main, or master.
func ResolveBaseBranch(ctx context.Context, runner *gitx.Runner, mode, specsRepoDir, pinnedRef string) string {
	opts := gitx.RunOptions{}
	if mode == config.ModeRemote {
		opts.GitDir = specsRepoDir
	} else {
		opts.Dir = specsRepoDir
	}

	// 1. If pinnedRef itself is a remote branch, target it directly.
	if pinnedRef != "" && pinnedRef != "HEAD" {
		if _, err := runner.Run(ctx, opts, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+pinnedRef); err == nil {
			return pinnedRef
		}
	}

	// 2. Check symbolic origin/HEAD
	if res, err := runner.Run(ctx, opts, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		ref := strings.TrimSpace(res.StdoutStr())
		if strings.HasPrefix(ref, "refs/remotes/origin/") {
			return strings.TrimPrefix(ref, "refs/remotes/origin/")
		}
	}

	// 3. Fallback to main or master if present on origin
	for _, cand := range []string{"main", "master"} {
		if _, err := runner.Run(ctx, opts, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+cand); err == nil {
			return cand
		}
	}
	return "main"
}

// DefaultProviders returns the built-in multi-provider PR adapter registry.
func DefaultProviders() []Provider {
	return []Provider{
		NewGitHubProvider(),
		NewGitLabProvider(),
	}
}

// CreateOrUpdate selects the matching provider for req.RemoteURL and opens or updates a PR/MR,
// degrading gracefully with PR_CLI_UNAVAILABLE or AUTH_REQUIRED when CLI/auth is unavailable.
func CreateOrUpdate(ctx context.Context, req Request) (Response, error) {
	host, slug, ok := ParseRemoteHostAndSlug(req.RemoteURL)
	if !ok {
		return Response{}, errs.New(errs.ErrPRCLIUnavailable, "remote URL is local or unsupported for automatic PR creation; open a PR manually from branch "+req.Branch)
	}
	req.Host = host
	req.RepoSlug = slug
	if req.Timeout <= 0 {
		req.Timeout = gitx.DefaultNetworkTimeout
	}

	for _, p := range DefaultProviders() {
		if !p.Matches(host) {
			continue
		}
		manual := p.ManualCompareURL(req)
		if !p.Available() {
			return Response{Provider: p.Name(), ManualURL: manual},
				errs.New(errs.ErrPRCLIUnavailable, p.Name()+" PR CLI not found in PATH; open PR manually at "+manual)
		}
		resp, err := p.CreateOrUpdate(ctx, req)
		if resp.ManualURL == "" {
			resp.ManualURL = manual
		}
		if resp.Provider == "" {
			resp.Provider = p.Name()
		}
		return resp, err
	}

	return Response{}, errs.New(errs.ErrPRCLIUnavailable, "no automated PR provider registered for host "+host+"; open a PR manually from branch "+req.Branch)
}
