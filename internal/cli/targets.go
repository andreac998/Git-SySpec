package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

var scpRemoteTargetRe = regexp.MustCompile(`^[^/\s:@]+(:[^/\s@]*)?@[^/\s:]+:.+$`)

// IsRemoteURL reports whether raw looks like a Git remote URL (scheme://... or SCP user@host:path).
func IsRemoteURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	if strings.Contains(s, "://") {
		return true
	}
	return scpRemoteTargetRe.MatchString(s)
}

// ClassifyInitTarget infers whether a positional `git syspec init <target>` argument
// points to a remote specs repository (URL, external/absolute path, .git path, or bare repo)
// or a local embedded directory inside the code repository.
func ClassifyInitTarget(repoTopLevel, raw string) string {
	s := strings.TrimSpace(raw)
	if IsRemoteURL(s) {
		return config.ModeRemote
	}
	if filepath.IsAbs(s) {
		return config.ModeRemote
	}
	slash := strings.ReplaceAll(s, "\\", "/")
	if slash == ".." || strings.HasPrefix(slash, "../") {
		return config.ModeRemote
	}
	trimmed := strings.TrimSuffix(slash, "/")
	if strings.HasSuffix(strings.ToLower(trimmed), ".git") {
		return config.ModeRemote
	}
	candidate := s
	if repoTopLevel != "" {
		candidate = filepath.Join(repoTopLevel, filepath.FromSlash(s))
	}
	if isBareGitDir(candidate) {
		return config.ModeRemote
	}
	return config.ModeEmbedded
}

func isBareGitDir(dir string) bool {
	headInfo, err := os.Stat(filepath.Join(dir, "HEAD"))
	if err != nil || headInfo.IsDir() {
		return false
	}
	objInfo, err := os.Stat(filepath.Join(dir, "objects"))
	if err != nil || !objInfo.IsDir() {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return false
	}
	return true
}

// ResolveConfigCommitMode computes effective (commitConfig, stage) behavior for
// `start`, `mark`, and `sync`: auto-commit `.syspec.json` by default unless `--stage`
// or `--no-commit` is passed (or HEAD is unborn without explicit `--commit-config`).
func ResolveConfigCommitMode(commitConfigFlag, stageFlag, noCommitFlag, unbornHead bool) (bool, bool, error) {
	if commitConfigFlag && noCommitFlag {
		return false, false, errs.New(errs.ErrInvalidArgument, "cannot combine --commit-config and --no-commit")
	}
	if commitConfigFlag && stageFlag {
		return false, false, errs.New(errs.ErrInvalidArgument, "cannot combine --commit-config and --stage")
	}
	if stageFlag {
		return false, true, nil
	}
	if noCommitFlag {
		return false, false, nil
	}
	if unbornHead && !commitConfigFlag {
		return false, false, nil
	}
	return true, false, nil
}
