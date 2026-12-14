package errs

import "fmt"

// Exit codes defined by the git-syspec CLI contract.
const (
	ExitOK    = 0
	ExitError = 1
	ExitDrift = 2
)

// Spec and drift status codes.
const (
	StatusAligned        = "ALIGNED"
	StatusUnknown        = "UNKNOWN"
	StatusBuilding       = "BUILDING"
	StatusSpecDrift      = "SPEC_DRIFT"
	StatusSpecMoved      = "SPEC_MOVED"
	StatusSpecRemoved    = "SPEC_REMOVED"
	StatusFilterChanged  = "FILTER_CHANGED"
	StatusCaseMismatch   = "CASE_MISMATCH"
	StatusCodeShifted    = "CODE_SHIFTED"
	StatusRevertedCommit = "REVERTED_COMMIT"
	StatusCommitOrphaned = "COMMIT_ORPHANED"
	StatusShallowHistory = "SHALLOW_HISTORY"
	StatusUnmergedCommit = "UNMERGED_COMMIT"
)

// Upstream and proposal signal codes.
const (
	CodeRefDiverged         = "REF_DIVERGED"
	CodeUpstreamSpecChanged = "UPSTREAM_SPEC_CHANGED"
)

// Advisory warning codes.
const (
	WarnDetachedHead         = "DETACHED_HEAD"
	WarnSubmodulePresent     = "SUBMODULE_PRESENT"
	WarnSparseCheckoutActive = "SPARSE_CHECKOUT_ACTIVE"
	WarnLFSPointerDetected   = "LFS_POINTER_DETECTED"
	WarnAgentBlockMissing    = "AGENT_BLOCK_MISSING"
	WarnStaleLockRecovered   = "STALE_LOCK_RECOVERED"
	WarnUnbornHead           = "UNBORN_HEAD"
)

// Explicit error codes.
const (
	ErrNotAGitRepo              = "NOT_A_GIT_REPO"
	ErrUnbornHead               = "UNBORN_HEAD"
	ErrInvalidArgument          = "INVALID_ARGUMENT"
	ErrCredentialsInURL         = "CREDENTIALS_IN_URL_FORBIDDEN"
	ErrPathOutOfBounds          = "PATH_OUT_OF_BOUNDS"
	ErrSpecsRepoNotFound        = "SPECS_REPO_NOT_FOUND"
	ErrConfigNotFound           = "CONFIG_NOT_FOUND"
	ErrConfigCorrupted          = "CONFIG_CORRUPTED"
	ErrUnsupportedSchemaVersion = "UNSUPPORTED_SCHEMA_VERSION"
	ErrLockBusy                 = "LOCK_BUSY"
	ErrAmbiguousSpec            = "AMBIGUOUS_SPEC"
	ErrSpecNotFound             = "SPEC_NOT_FOUND"
	ErrSpecAlreadyBuilding      = "SPEC_ALREADY_BUILDING"
	ErrDiffBaseUnavailable      = "DIFF_BASE_UNAVAILABLE"
	ErrReadOnlyMode             = "READ_ONLY_MODE"
	ErrAgentMarkersAmbiguous    = "AGENT_MARKERS_AMBIGUOUS"
	ErrSpecsWorktreeBusy        = "SPECS_WORKTREE_BUSY"
	ErrBranchInUse              = "BRANCH_IN_USE"
	ErrHookInterrupted          = "HOOK_INTERRUPTED"
	ErrCommitFailed             = "COMMIT_FAILED"
	ErrAuthRequired             = "AUTH_REQUIRED"
	ErrPushFailed               = "PUSH_FAILED"
	ErrPRCLIUnavailable         = "PR_CLI_UNAVAILABLE"
	ErrGitCommandFailed         = "GIT_ERROR"
	ErrInternal                 = "INTERNAL_ERROR"
)

// Warning represents a structured non-fatal diagnostic emitted in JSON output.
type Warning struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Error is a structured domain error with a deterministic contract code.
type Error struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Cause   error          `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// New constructs a structured Error.
func New(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Wrap constructs a structured Error wrapping an underlying cause.
func Wrap(code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Cause: cause}
}

// WithDetails attaches structured details to an Error and returns it.
func (e *Error) WithDetails(details map[string]any) *Error {
	e.Details = details
	return e
}

// As extracts a structured *Error if present.
func As(err error) (*Error, bool) {
	if err == nil {
		return nil, false
	}
	if ae, ok := err.(*Error); ok {
		return ae, true
	}
	type unwrapper interface{ Unwrap() error }
	for cur := err; cur != nil; {
		if ae, ok := cur.(*Error); ok {
			return ae, true
		}
		u, ok := cur.(unwrapper)
		if !ok {
			break
		}
		cur = u.Unwrap()
	}
	return nil, false
}

// IsBlockingDriftStatus returns true when a drift status should trigger exit code 2
// under --fail-on-drift. UNKNOWN, BUILDING, and heuristic/informational statuses do not block by default.
func IsBlockingDriftStatus(status string) bool {
	switch status {
	case StatusSpecDrift,
		StatusSpecMoved,
		StatusSpecRemoved,
		StatusFilterChanged,
		StatusCaseMismatch,
		StatusCommitOrphaned:
		return true
	default:
		return false
	}
}

// IsValidDriftStatus reports whether status is a recognized drift status for filtering (--status).
func IsValidDriftStatus(status string) bool {
	switch status {
	case StatusAligned,
		StatusUnknown,
		StatusBuilding,
		StatusSpecDrift,
		StatusSpecMoved,
		StatusSpecRemoved,
		StatusFilterChanged,
		StatusCaseMismatch,
		StatusCommitOrphaned,
		StatusShallowHistory:
		return true
	default:
		return false
	}
}
