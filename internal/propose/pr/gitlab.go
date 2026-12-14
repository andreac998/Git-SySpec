package pr

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/gitx"
	"github.com/andreac998/Git-SySpec/internal/security"
)

var glMRNumberRe = regexp.MustCompile(`/merge_requests/(\d+)\b`)

// GitLabProvider automates GitLab Merge Requests via the official `glab` CLI.
type GitLabProvider struct {
	Bin string
}

// NewGitLabProvider returns a GitLab MR adapter backed by `glab`.
func NewGitLabProvider() *GitLabProvider {
	return &GitLabProvider{Bin: "glab"}
}

func (g *GitLabProvider) Name() string { return "gitlab" }

func (g *GitLabProvider) Matches(host string) bool {
	h := strings.ToLower(host)
	return h == "gitlab.com" || strings.HasPrefix(h, "gitlab.") || strings.Contains(h, ".gitlab.")
}

func (g *GitLabProvider) Available() bool {
	bin := g.Bin
	if bin == "" {
		bin = "glab"
	}
	_, err := exec.LookPath(bin)
	return err == nil
}

func (g *GitLabProvider) ManualCompareURL(req Request) string {
	return fmt.Sprintf("https://%s/%s/-/merge_requests/new?merge_request[source_branch]=%s&merge_request[target_branch]=%s",
		req.Host, req.RepoSlug, req.Branch, req.BaseBranch)
}

func (g *GitLabProvider) CreateOrUpdate(ctx context.Context, req Request) (Response, error) {
	runCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()

	out, errOut, err := g.exec(runCtx, "mr", "create",
		"--repo", req.RepoSlug,
		"--source-branch", req.Branch,
		"--target-branch", req.BaseBranch,
		"--title", req.Title,
		"--description", req.Body,
		"--yes",
	)
	if err != nil {
		return Response{Provider: g.Name()}, classifyCLIErr(g.Name(), errOut, err)
	}

	mrURL := ""
	for _, line := range strings.Split(string(out), "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
			mrURL = l
		}
	}
	mrNum := 0
	if m := glMRNumberRe.FindStringSubmatch(mrURL); m != nil {
		mrNum, _ = strconv.Atoi(m[1])
	}

	return Response{
		Created:  true,
		URL:      mrURL,
		Number:   mrNum,
		Provider: g.Name(),
	}, nil
}

func (g *GitLabProvider) exec(ctx context.Context, args ...string) ([]byte, string, error) {
	bin := g.Bin
	if bin == "" {
		bin = "glab"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = gitx.BaseEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), security.MaskTextCredentials(strings.TrimSpace(stderr.String())), err
}
