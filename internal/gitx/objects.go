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
