package pr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/security"
)

var ghPRNumberRe = regexp.MustCompile(`/pull/(\d+)\b`)

// GitHubProvider automates GitHub Pull Requests via the official `gh` CLI.
type GitHubProvider struct {
	Bin string
}

// NewGitHubProvider returns a GitHub PR adapter backed by `gh`.
func NewGitHubProvider() *GitHubProvider {
	return &GitHubProvider{Bin: "gh"}
}

func (g *GitHubProvider) Name() string { return "github" }

func (g *GitHubProvider) Matches(host string) bool {
	h := strings.ToLower(host)
	return h == "github.com" || strings.HasSuffix(h, ".github.com")
}

func (g *GitHubProvider) Available() bool {
	bin := g.Bin
	if bin == "" {
		bin = "gh"
	}
	_, err := exec.LookPath(bin)
	return err == nil
}

func (g *GitHubProvider) ManualCompareURL(req Request) string {
	return fmt.Sprintf("https://%s/%s/compare/%s...%s?expand=1", req.Host, req.RepoSlug, req.BaseBranch, req.Branch)
}

func (g *GitHubProvider) CreateOrUpdate(ctx context.Context, req Request) (Response, error) {
	runCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()

	// 1. Check if an open PR already exists for req.Branch (idempotent anti-duplicate check)
	listOut, listErr, err := g.exec(runCtx, "pr", "list",
		"--repo", req.RepoSlug,
		"--head", req.Branch,
		"--state", "open",
		"--json", "number,url",
	)
	if err != nil {
		return Response{Provider: g.Name()}, classifyCLIErr(g.Name(), listErr, err)
	}

	var existing []struct {
		Number int    `json:"number"`
		URL    string `json:"url"`
	}
	if jErr := json.Unmarshal(listOut, &existing); jErr == nil && len(existing) > 0 {
		prItem := existing[0]
		_, _, _ = g.exec(runCtx, "pr", "edit", strconv.Itoa(prItem.Number),
			"--repo", req.RepoSlug,
			"--title", req.Title,
			"--body", req.Body,
		)
		return Response{
			Created:  false,
			Updated:  true,
			URL:      prItem.URL,
			Number:   prItem.Number,
			Provider: g.Name(),
		}, nil
	}

	// 2. Create new Pull Request
	createOut, createErr, err := g.exec(runCtx, "pr", "create",
		"--repo", req.RepoSlug,
		"--base", req.BaseBranch,
		"--head", req.Branch,
		"--title", req.Title,
		"--body", req.Body,
	)
	if err != nil {
		return Response{Provider: g.Name()}, classifyCLIErr(g.Name(), createErr, err)
	}

	prURL := strings.TrimSpace(string(createOut))
	// Take last non-empty line in case gh prints progress notes
	lines := strings.Split(prURL, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
			prURL = l
			break
		}
	}

	prNum := 0
	if m := ghPRNumberRe.FindStringSubmatch(prURL); m != nil {
		prNum, _ = strconv.Atoi(m[1])
	}

	return Response{
		Created:  true,
		Updated:  false,
		URL:      prURL,
		Number:   prNum,
		Provider: g.Name(),
	}, nil
}

func (g *GitHubProvider) exec(ctx context.Context, args ...string) ([]byte, string, error) {
	bin := g.Bin
	if bin == "" {
		bin = "gh"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = gitx.BaseEnv("GH_PROMPT_DISABLED=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), security.MaskTextCredentials(strings.TrimSpace(stderr.String())), err
}

func classifyCLIErr(provider, stderr string, cause error) *errs.Error {
	lower := strings.ToLower(stderr)
	if strings.Contains(lower, "auth") ||
		strings.Contains(lower, "login") ||
		strings.Contains(lower, "token") ||
		strings.Contains(lower, "401") ||
		strings.Contains(lower, "403") ||
		strings.Contains(lower, "not logged into") {
		return errs.Wrap(errs.ErrAuthRequired, provider+" PR CLI authentication required: "+stderr, cause)
	}
	return errs.Wrap(errs.ErrPRCLIUnavailable, provider+" PR CLI failed: "+stderr, cause)
}
