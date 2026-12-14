package security

import (
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// ValidateNonEmptyArg rejects empty strings, NUL bytes, and control characters.
func ValidateNonEmptyArg(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return errs.New(errs.ErrInvalidArgument, name+" must not be empty")
	}
	return ValidateSafeArg(name, value)
}

// ValidateSafeArg checks for NUL bytes or disallowed control chars.
func ValidateSafeArg(name, value string) error {
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b == 0 || (b < 0x20 && b != '\t') {
			return errs.New(errs.ErrInvalidArgument, name+" contains disallowed control characters")
		}
	}
	return nil
}

// ValidateRefArg rejects malformed Git refs or option-injection leading hyphens.
func ValidateRefArg(name, ref string) error {
	if err := ValidateNonEmptyArg(name, ref); err != nil {
		return err
	}
	if strings.HasPrefix(ref, "-") {
		return errs.New(errs.ErrInvalidArgument, name+" must not start with '-'")
	}
	if strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.ContainsAny(ref, " \t\r\n~^:?*[\\") {
		return errs.New(errs.ErrInvalidArgument, name+" contains invalid Git ref characters")
	}
	if strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".") || strings.HasSuffix(ref, ".lock") {
		return errs.New(errs.ErrInvalidArgument, name+" has invalid Git ref suffix")
	}
	return nil
}

// ValidateCommitArg validates a commit SHA or ref-like identifier passed to --commit.
func ValidateCommitArg(commit string) error {
	if err := ValidateNonEmptyArg("--commit", commit); err != nil {
		return err
	}
	if strings.HasPrefix(commit, "-") {
		return errs.New(errs.ErrInvalidArgument, "--commit must not start with '-'")
	}
	if strings.ContainsAny(commit, " \t\r\n") {
		return errs.New(errs.ErrInvalidArgument, "--commit must not contain whitespace")
	}
	return nil
}

// ValidateSpecArg validates the raw --spec argument before normalization or SHA lookup.
func ValidateSpecArg(spec string) error {
	if err := ValidateNonEmptyArg("--spec", spec); err != nil {
		return err
	}
	if strings.HasPrefix(spec, "-") {
		return errs.New(errs.ErrInvalidArgument, "--spec must not start with '-'")
	}
	return nil
}

// IsHexSHA reports whether s looks like a valid hex SHA prefix/full hash (7..64 hex chars).
func IsHexSHA(s string) bool {
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
