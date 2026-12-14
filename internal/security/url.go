package security

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

var (
	// Matches SCP-style SSH remotes like git@github.com:org/repo.git or user:pass@host:repo.git
	scpStyleRe = regexp.MustCompile(`^([^/\s:@]+)(:([^/\s@]*))?@([^/\s:]+):(.+)$`)
	// Matches embedded credentials in URLs for masking in logs/errors.
	urlCredMaskRe = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@]+)@`)
)

// ValidateRemoteURL ensures a remote repository URL or local path does not contain
// plaintext credentials or tokens, returning CREDENTIALS_IN_URL_FORBIDDEN if detected.
func ValidateRemoteURL(raw string) error {
	if err := ValidateNonEmptyArg("remote URL", raw); err != nil {
		return err
	}
	if strings.HasPrefix(raw, "-") {
		return errs.New(errs.ErrInvalidArgument, "remote URL must not start with '-'")
	}

	// Check scheme-based URLs (http, https, ssh, git, file, etc.)
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return errs.Wrap(errs.ErrInvalidArgument, "invalid remote URL format", err)
		}
		if u.User != nil {
			scheme := strings.ToLower(u.Scheme)
			_, hasPass := u.User.Password()
			username := u.User.Username()
			// Any password in any scheme is strictly forbidden.
			if hasPass {
				return errs.New(errs.ErrCredentialsInURL, "plaintext credentials in remote URL are forbidden").
					WithDetails(map[string]any{"url": MaskURL(raw)})
			}
			// In HTTP/HTTPS, even a single userinfo token (e.g. https://ghp_xxx@github.com/...) is forbidden.
			if scheme == "http" || scheme == "https" {
				return errs.New(errs.ErrCredentialsInURL, "credentials or tokens in HTTP(S) URL are forbidden").
					WithDetails(map[string]any{"url": MaskURL(raw)})
			}
			// In ssh://, allow standard username without password (e.g. ssh://git@github.com/org/repo.git).
			if scheme != "ssh" && username != "" {
				return errs.New(errs.ErrCredentialsInURL, "userinfo in remote URL is forbidden for scheme "+scheme).
					WithDetails(map[string]any{"url": MaskURL(raw)})
			}
		}
		// Reject query/fragment secrets such as ?token=... or ?access_token=...
		qLower := strings.ToLower(u.RawQuery)
		if strings.Contains(qLower, "token=") || strings.Contains(qLower, "password=") || strings.Contains(qLower, "secret=") {
			return errs.New(errs.ErrCredentialsInURL, "credential query parameters in remote URL are forbidden").
				WithDetails(map[string]any{"url": MaskURL(raw)})
		}
		return nil
	}

	// Check SCP-style SSH URLs: user@host:path vs user:pass@host:path
	if m := scpStyleRe.FindStringSubmatch(raw); m != nil {
		// m[2] is ":password"
		if m[2] != "" {
			return errs.New(errs.ErrCredentialsInURL, "plaintext password in SSH remote URL is forbidden").
				WithDetails(map[string]any{"url": MaskURL(raw)})
		}
		return nil
	}

	// Otherwise treat as local filesystem path (allowed for local/bare specs-repo).
	return nil
}

// MaskURL obscures any credentials/tokens embedded in a URL string before emitting
// it to stderr, logs, or JSON error details.
func MaskURL(raw string) string {
	masked := urlCredMaskRe.ReplaceAllString(raw, `${1}***@`)
	if m := scpStyleRe.FindStringSubmatch(masked); m != nil && m[2] != "" {
		masked = m[1] + ":***@" + m[4] + ":" + m[5]
	}
	if idx := strings.Index(masked, "?"); idx >= 0 {
		q := strings.ToLower(masked[idx:])
		if strings.Contains(q, "token=") || strings.Contains(q, "password=") || strings.Contains(q, "secret=") {
			masked = masked[:idx] + "?***"
		}
	}
	return masked
}

// MaskTextCredentials masks any credentialed URLs inside arbitrary diagnostic text
// (such as git stderr output).
func MaskTextCredentials(text string) string {
	return urlCredMaskRe.ReplaceAllString(text, `${1}***@`)
}
