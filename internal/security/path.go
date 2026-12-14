package security

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// NormalizeSpecPath resolves a relative or root-prefixed spec path into a canonical
// POSIX, Unicode NFC path relative to root, rejecting any escape outside root with
// PATH_OUT_OF_BOUNDS.
func NormalizeSpecPath(root, raw string) (string, error) {
	if err := ValidateNonEmptyArg("spec path", raw); err != nil {
		return "", err
	}

	cleanedRaw := strings.TrimSpace(raw)
	// Reject Windows drive-letter or UNC paths unless they cleanly reside under root.
	isAbsRaw := filepath.IsAbs(cleanedRaw) || strings.HasPrefix(cleanedRaw, "/") || strings.HasPrefix(cleanedRaw, "\\")
	var rel string
	if isAbsRaw {
		if root == "" {
			return "", errs.New(errs.ErrPathOutOfBounds, "absolute path is outside allowed perimeter: "+raw)
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			return "", errs.Wrap(errs.ErrInternal, "failed to resolve root path", err)
		}
		absTarget, err := filepath.Abs(cleanedRaw)
		if err != nil {
			return "", errs.Wrap(errs.ErrInvalidArgument, "failed to resolve target path", err)
		}
		r, err := filepath.Rel(absRoot, absTarget)
		if err != nil {
			return "", errs.New(errs.ErrPathOutOfBounds, "path escapes repository perimeter: "+raw)
		}
		rel = r
	} else {
		rel = cleanedRaw
	}

	// Convert all path separators to POSIX '/' and clean ./ and ../ segments.
	posix := strings.ReplaceAll(rel, "\\", "/")
	posix = path.Clean(posix)
	posix = strings.TrimPrefix(posix, "./")

	if posix == "" || posix == "." || posix == ".." || strings.HasPrefix(posix, "../") || strings.HasPrefix(posix, "/") {
		return "", errs.New(errs.ErrPathOutOfBounds, "path escapes repository perimeter: "+raw)
	}

	// Apply Unicode NFC normalization across all path segments.
	posix = norm.NFC.String(posix)

	// Extra safety: ensure no segment is Windows drive-prefixed like C:foo
	if len(posix) >= 2 && posix[1] == ':' {
		return "", errs.New(errs.ErrPathOutOfBounds, "drive-qualified path is outside perimeter: "+raw)
	}

	return posix, nil
}

// NormalizeRelativeWithin converts a relative path inside a subdirectory to NFC POSIX
// without permitting traversal above the base.
func NormalizeRelativeWithin(rel string) (string, error) {
	return NormalizeSpecPath("", rel)
}

// JoinWithinRoot safely joins a validated POSIX spec path onto root, guaranteeing
// the resolved OS path remains inside root.
func JoinWithinRoot(root, posixPath string) (string, error) {
	normPath, err := NormalizeSpecPath(root, posixPath)
	if err != nil {
		return "", err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", errs.Wrap(errs.ErrInternal, "failed to resolve root directory", err)
	}
	full := filepath.Join(absRoot, filepath.FromSlash(normPath))
	rel, err := filepath.Rel(absRoot, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errs.New(errs.ErrPathOutOfBounds, "resolved path escapes root perimeter: "+posixPath)
	}
	return full, nil
}

// CheckCaseMismatch inspects actual on-disk directory entries under root to detect
// whether posixPath exists on a case-insensitive filesystem (Windows/macOS) with
// different letter casing. Returns (actualPosixNFC, mismatch, exists, err).
func CheckCaseMismatch(root, posixPath string) (string, bool, bool, error) {
	normPath, err := NormalizeSpecPath(root, posixPath)
	if err != nil {
		return "", false, false, err
	}
	segments := strings.Split(normPath, "/")
	curDir := root
	actualSegments := make([]string, 0, len(segments))
	mismatch := false

	for _, seg := range segments {
		entries, err := os.ReadDir(curDir)
		if err != nil {
			if os.IsNotExist(err) {
				return "", false, false, nil
			}
			return "", false, false, err
		}
		var exactMatch string
		var foldMatch string
		for _, e := range entries {
			nameNFC := norm.NFC.String(e.Name())
			if nameNFC == seg {
				exactMatch = nameNFC
				break
			}
			if foldMatch == "" && strings.EqualFold(nameNFC, seg) {
				foldMatch = nameNFC
			}
		}
		if exactMatch != "" {
			actualSegments = append(actualSegments, exactMatch)
			curDir = filepath.Join(curDir, exactMatch)
		} else if foldMatch != "" {
			mismatch = true
			actualSegments = append(actualSegments, foldMatch)
			curDir = filepath.Join(curDir, foldMatch)
		} else {
			return "", false, false, nil
		}
	}

	return strings.Join(actualSegments, "/"), mismatch, true, nil
}
