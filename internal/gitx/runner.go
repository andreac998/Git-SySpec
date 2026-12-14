package gitx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/security"
)

const (
	DefaultLocalTimeout   = 20 * time.Second
	DefaultNetworkTimeout = 45 * time.Second
)

// Runner executes git commands with strict non-interactive security defaults.
type Runner struct {
	GitBin         string
	LocalTimeout   time.Duration
	NetworkTimeout time.Duration
}

// NewRunner creates a Runner respecting SYSPEC_NET_TIMEOUT if configured.
func NewRunner() *Runner {
	netTimeout := DefaultNetworkTimeout
	if raw := strings.TrimSpace(os.Getenv("SYSPEC_NET_TIMEOUT")); raw != "" {
		if sec, err := strconv.Atoi(raw); err == nil && sec > 0 {
			netTimeout = time.Duration(sec) * time.Second
		}
	}
	return &Runner{
		GitBin:         "git",
		LocalTimeout:   DefaultLocalTimeout,
		NetworkTimeout: netTimeout,
	}
}

// Result captures the raw output and exit status of a git command.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// StdoutStr returns trimmed stdout as string.
func (r Result) StdoutStr() string {
	return strings.TrimSpace(string(r.Stdout))
}

// StderrStr returns credential-masked stderr as string.
func (r Result) StderrStr() string {
	return strings.TrimSpace(security.MaskTextCredentials(string(r.Stderr)))
}

// RunOptions controls execution behavior of a git invocation.
type RunOptions struct {
	Dir       string
	GitDir    string
	Network   bool
	Stdin     []byte
	ExtraEnv  []string
	Timeout   time.Duration
}

// BaseEnv builds a hardened, non-interactive environment for git subprocesses.
func BaseEnv(extra ...string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+6+len(extra))
	for _, kv := range env {
		key := kv
		if idx := strings.IndexByte(kv, '='); idx >= 0 {
			key = kv[:idx]
		}
		upper := strings.ToUpper(key)
		switch upper {
		case "GIT_TERMINAL_PROMPT", "GIT_ASKPASS", "GCM_INTERACTIVE", "LC_ALL", "LANG":
			continue
		}
		filtered = append(filtered, kv)
	}
	filtered = append(filtered,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"GCM_INTERACTIVE=never",
		"LC_ALL=C",
		"LANG=C",
	)
	filtered = append(filtered, extra...)
	return filtered
}

// Run executes git with the provided options and arguments.
func (r *Runner) Run(ctx context.Context, opts RunOptions, args ...string) (Result, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		if opts.Network {
			timeout = r.NetworkTimeout
		} else {
			timeout = r.LocalTimeout
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+2)
	if opts.GitDir != "" {
		fullArgs = append(fullArgs, "--git-dir", opts.GitDir)
	}
	fullArgs = append(fullArgs, args...)

	gitBin := r.GitBin
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.CommandContext(runCtx, gitBin, fullArgs...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	cmd.Env = BaseEnv(opts.ExtraEnv...)
	if opts.Stdin != nil {
		cmd.Stdin = bytes.NewReader(opts.Stdin)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := Result{
		Stdout: stdout.Bytes(),
		Stderr: stderr.Bytes(),
	}
	if err == nil {
		return res, nil
	}

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		res.ExitCode = -1
		return res, errs.Wrap(errs.ErrGitCommandFailed, "git command timed out", runCtx.Err())
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
	} else {
		res.ExitCode = 1
	}
	return res, err
}

// RunWithPathspecs executes a git command always inserting "--" before pathspecs.
func (r *Runner) RunWithPathspecs(ctx context.Context, opts RunOptions, args []string, pathspecs []string) (Result, error) {
	combined := make([]string, 0, len(args)+1+len(pathspecs))
	combined = append(combined, args...)
	if len(pathspecs) > 0 {
		combined = append(combined, "--")
		combined = append(combined, pathspecs...)
	}
	return r.Run(ctx, opts, combined...)
}

// CheckGitAvailable verifies git is callable in PATH.
func (r *Runner) CheckGitAvailable(ctx context.Context) error {
	_, err := r.Run(ctx, RunOptions{}, "--version")
	if err != nil {
		return errs.Wrap(errs.ErrGitCommandFailed, "git executable is not available", err)
	}
	return nil
}

// ClassifyAuthError inspects git stderr for authentication or permission failures.
func ClassifyAuthError(stderr string) bool {
	lower := strings.ToLower(stderr)
	// Missing/unconfigured remote is a push/transport error, not an auth failure.
	nonAuthIndicators := []string{
		"does not appear to be a git repository",
		"no configured push destination",
		"not a git repository",
	}
	for _, na := range nonAuthIndicators {
		if strings.Contains(lower, na) {
			return false
		}
	}
	indicators := []string{
		"authentication failed",
		"could not read username",
		"could not read password",
		"terminal prompts disabled",
		"permission denied (publickey)",
		"permission denied",
		"access denied",
		"401",
		"403",
		"unauthorized",
		"could not read from remote repository",
	}
	for _, ind := range indicators {
		if strings.Contains(lower, ind) {
			return true
		}
	}
	return false
}

// ClassifyCommitError distinguishes hook interruptions from generic commit failures.
func ClassifyCommitError(stderr string, cause error) *errs.Error {
	lower := strings.ToLower(stderr)
	hookIndicators := []string{
		"pre-commit",
		"commit-msg",
		"prepare-commit-msg",
		"post-commit",
		"hook",
		"husky",
		"lefthook",
	}
	for _, ind := range hookIndicators {
		if strings.Contains(lower, ind) {
			return errs.Wrap(errs.ErrHookInterrupted, "git commit interrupted by local git hook: "+security.MaskTextCredentials(strings.TrimSpace(stderr)), cause)
		}
	}
	return errs.Wrap(errs.ErrCommitFailed, "git commit failed: "+security.MaskTextCredentials(strings.TrimSpace(stderr)), cause)
}
