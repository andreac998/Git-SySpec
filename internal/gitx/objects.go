package gitx

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// TreeEntry represents a single entry in a Git tree object.
type TreeEntry struct {
	Mode string
	Type string
	OID  string
	Path string // Normalized NFC POSIX path
}

// IsBlob returns true for regular or executable file blobs.
func (e TreeEntry) IsBlob() bool {
	return e.Type == "blob" && e.Mode != "120000"
}

// IsSymlink returns true for Git symlink blobs (mode 120000).
func (e TreeEntry) IsSymlink() bool {
	return e.Mode == "120000"
}

// IsSubmodule returns true for Git gitlink entries (mode 160000).
func (e TreeEntry) IsSubmodule() bool {
	return e.Mode == "160000" || e.Type == "commit"
}

// ListTree reads all recursive tree entries at commitOrTree directly from the Git object DB.
func (r *Runner) ListTree(ctx context.Context, gitDir, commitOrTree string) ([]TreeEntry, error) {
	res, err := r.Run(ctx, RunOptions{GitDir: gitDir}, "ls-tree", "-r", "-z", commitOrTree)
	if err != nil {
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "git ls-tree failed: "+res.StderrStr(), err)
	}
	rawEntries := bytes.Split(res.Stdout, []byte{0})
	entries := make([]TreeEntry, 0, len(rawEntries))
	for _, raw := range rawEntries {
		if len(raw) == 0 {
			continue
		}
		tabIdx := bytes.IndexByte(raw, '\t')
		if tabIdx <= 0 {
			continue
		}
		metaFields := strings.Fields(string(raw[:tabIdx]))
		if len(metaFields) < 3 {
			continue
		}
		p := norm.NFC.String(strings.ReplaceAll(string(raw[tabIdx+1:]), "\\", "/"))
		entries = append(entries, TreeEntry{
			Mode: metaFields[0],
			Type: metaFields[1],
			OID:  metaFields[2],
			Path: p,
		})
	}
	return entries, nil
}

// BatchObjectReader streams blobs directly from a Git object database using a single
// `git --git-dir <dir> cat-file --batch` subprocess without touching the working tree.
type BatchObjectReader struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr bytes.Buffer
}

// OpenBatchObjectReader starts a streaming cat-file --batch session.
func (r *Runner) OpenBatchObjectReader(ctx context.Context, gitDir string) (*BatchObjectReader, error) {
	gitBin := r.GitBin
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.CommandContext(ctx, gitBin, "--git-dir", gitDir, "cat-file", "--batch")
	cmd.Env = BaseEnv()

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "cannot open stdin pipe for git cat-file", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "cannot open stdout pipe for git cat-file", err)
	}
	br := &BatchObjectReader{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReaderSize(stdoutPipe, 64*1024),
	}
	cmd.Stderr = &br.stderr

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "cannot start git cat-file --batch", err)
	}
	return br, nil
}

// ReadObject invokes fn with a streaming reader over the exact bytes of oid.
// The caller does not need to buffer the whole object in memory.
func (b *BatchObjectReader) ReadObject(oid string, fn func(objType string, size int64, r io.Reader) error) error {
	if _, err := io.WriteString(b.stdin, oid+"\n"); err != nil {
		return errs.Wrap(errs.ErrGitCommandFailed, "failed writing oid to cat-file --batch", err)
	}
	header, err := b.stdout.ReadString('\n')
	if err != nil {
		return errs.Wrap(errs.ErrGitCommandFailed, "failed reading cat-file --batch header", err)
	}
	header = strings.TrimRight(header, "\r\n")
	if strings.HasSuffix(header, " missing") {
		return errs.New(errs.ErrSpecNotFound, "git object missing: "+oid)
	}
	parts := strings.Fields(header)
	if len(parts) < 3 {
		return errs.New(errs.ErrGitCommandFailed, fmt.Sprintf("unexpected cat-file header: %q", header))
	}
	objType := parts[1]
	size, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || size < 0 {
		return errs.New(errs.ErrGitCommandFailed, fmt.Sprintf("invalid object size in cat-file header: %q", header))
	}

	lr := &io.LimitedReader{R: b.stdout, N: size}
	fnErr := fn(objType, size, lr)

	// Drain any unread object bytes so the stream stays synchronized.
	if lr.N > 0 {
		if _, err := io.Copy(io.Discard, lr); err != nil && fnErr == nil {
			fnErr = err
		}
	}
	// Consume trailing newline emitted by cat-file --batch after each object payload.
	if _, err := b.stdout.ReadByte(); err != nil && fnErr == nil {
		fnErr = err
	}
	return fnErr
}

// Close terminates the cat-file --batch session cleanly.
func (b *BatchObjectReader) Close() error {
	if b == nil {
		return nil
	}
	_ = b.stdin.Close()
	return b.cmd.Wait()
}

// EmptyTreeSHA is Git's universal canonical empty tree SHA-1 object ID.
const EmptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// DiffUnified computes a unified diff between baseCommit and targetCommit restricted to pathspec
// via `git diff --no-ext-diff --no-color -U<context> <base> <target> -- <pathspec>`.
func (r *Runner) DiffUnified(ctx context.Context, opts RunOptions, baseCommit, targetCommit, pathspec string, contextLines int) (string, []string, error) {
	if contextLines < 0 {
		contextLines = 3
	}
	if baseCommit == "" {
		baseCommit = EmptyTreeSHA
	}
	args := []string{"diff", "--no-ext-diff", "--no-color", fmt.Sprintf("-U%d", contextLines), baseCommit, targetCommit}
	res, err := r.RunWithPathspecs(ctx, opts, args, []string{pathspec})
	if err != nil {
		return "", nil, errs.Wrap(errs.ErrGitCommandFailed, "git diff failed: "+res.StderrStr(), err)
	}
	nameRes, nameErr := r.RunWithPathspecs(ctx, opts, []string{"diff", "--no-ext-diff", "--name-only", "-z", baseCommit, targetCommit}, []string{pathspec})
	var changed []string
	if nameErr == nil && len(nameRes.Stdout) > 0 {
		for _, tok := range bytes.Split(nameRes.Stdout, []byte{0}) {
			if len(tok) == 0 {
				continue
			}
			changed = append(changed, norm.NFC.String(strings.ReplaceAll(string(tok), "\\", "/")))
		}
	}
	return string(res.Stdout), changed, nil
}

// LogCommitsForPath lists up to maxCount commit SHAs touching pathspec reachable from targetCommit.
func (r *Runner) LogCommitsForPath(ctx context.Context, opts RunOptions, targetCommit, pathspec string, maxCount int) ([]string, error) {
	if maxCount <= 0 {
		maxCount = 50
	}
	args := []string{"log", fmt.Sprintf("-n%d", maxCount), "--format=%H", targetCommit}
	res, err := r.RunWithPathspecs(ctx, opts, args, []string{pathspec})
	if err != nil {
		return nil, errs.Wrap(errs.ErrGitCommandFailed, "git log failed: "+res.StderrStr(), err)
	}
	var commits []string
	for _, line := range strings.Split(strings.TrimSpace(string(res.Stdout)), "\n") {
		sha := strings.TrimSpace(line)
		if sha != "" {
			commits = append(commits, sha)
		}
	}
	return commits, nil
}

// GitVersion returns the raw version string and parsed (major, minor) from `git --version`.
func (r *Runner) GitVersion(ctx context.Context) (raw string, major, minor int, err error) {
	res, runErr := r.Run(ctx, RunOptions{}, "--version")
	if runErr != nil {
		return "", 0, 0, errs.Wrap(errs.ErrGitCommandFailed, "git executable unavailable: "+res.StderrStr(), runErr)
	}
	raw = res.StdoutStr()
	// Expected format: "git version 2.43.0..."
	fields := strings.Fields(raw)
	for _, f := range fields {
		parts := strings.Split(f, ".")
		if len(parts) >= 2 {
			maj, e1 := strconv.Atoi(parts[0])
			min, e2 := strconv.Atoi(parts[1])
			if e1 == nil && e2 == nil {
				return raw, maj, min, nil
			}
		}
	}
	return raw, 0, 0, nil
}

// CheckRemoteAccess probes remote URL reachability non-interactively via `git ls-remote --heads <url>`.
func (r *Runner) CheckRemoteAccess(ctx context.Context, remoteURL string) error {
	res, err := r.Run(ctx, RunOptions{Network: true}, "ls-remote", "--heads", remoteURL)
	if err != nil {
		stderr := res.StderrStr()
		if ClassifyAuthError(stderr) {
			return errs.Wrap(errs.ErrAuthRequired, "remote authentication failed: "+stderr, err)
		}
		return errs.Wrap(errs.ErrGitCommandFailed, "remote access failed: "+stderr, err)
	}
	return nil
}
