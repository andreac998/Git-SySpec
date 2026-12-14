package lock

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// DefaultTTL is the age after which a lock file is considered stale even if PID check is inconclusive.
const DefaultTTL = 5 * time.Minute

// Metadata is written inside the lock file for stale-lock inspection and crash recovery.
type Metadata struct {
	PID       int    `json:"pid"`
	Hostname  string `json:"hostname"`
	CreatedAt string `json:"createdAt"`
	Command   string `json:"command"`
}

// FileLock represents an acquired advisory lock file.
type FileLock struct {
	Path      string
	Recovered bool
	ownerPID  int
}

// Acquire creates an exclusive lock file at lockPath.
// If an existing lock belongs to a dead local PID, exceeds ttl, or forceUnlock is true,
// the lock is safely recovered and FileLock.Recovered is set to true (STALE_LOCK_RECOVERED).
// Otherwise returns LOCK_BUSY.
func Acquire(lockPath, command string, forceUnlock bool, ttl time.Duration) (*FileLock, error) {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return nil, errs.Wrap(errs.ErrInternal, "cannot create lock parent directory", err)
	}

	host, _ := os.Hostname()
	now := time.Now().UTC()
	meta := Metadata{
		PID:       os.Getpid(),
		Hostname:  host,
		CreatedAt: now.Format(time.RFC3339),
		Command:   command,
	}
	payload, err := json.Marshal(meta)
	if err != nil {
		return nil, errs.Wrap(errs.ErrInternal, "failed encoding lock metadata", err)
	}

	recovered := false
	for attempt := 0; attempt < 2; attempt++ {
		f, openErr := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if openErr == nil {
			_, wErr := f.Write(payload)
			sErr := f.Sync()
			cErr := f.Close()
			if wErr != nil || sErr != nil || cErr != nil {
				_ = os.Remove(lockPath)
				return nil, errs.Wrap(errs.ErrInternal, "failed writing lock file", errors.Join(wErr, sErr, cErr))
			}
			return &FileLock{
				Path:      lockPath,
				Recovered: recovered,
				ownerPID:  meta.PID,
			}, nil
		}

		if !os.IsExist(openErr) {
			return nil, errs.Wrap(errs.ErrInternal, "cannot acquire lock file", openErr)
		}

		// Lock exists: inspect whether it is stale or force-unlocked.
		existing, info, parseErr := readExistingLock(lockPath)
		stale := forceUnlock
		staleReason := "force-unlock"

		if !stale {
			if parseErr != nil {
				// Corrupt/empty lock file: consider stale if older than 5 seconds (avoid racing active writer).
				if info != nil && time.Since(info.ModTime()) > 5*time.Second {
					stale = true
					staleReason = "corrupt-stale-lock"
				}
			} else {
				created, tErr := time.Parse(time.RFC3339, existing.CreatedAt)
				if tErr == nil && now.Sub(created) > ttl {
					stale = true
					staleReason = "ttl-expired"
				} else if existing.Hostname == host && !isProcessAlive(existing.PID) {
					stale = true
					staleReason = "dead-pid"
				}
			}
		}

		if !stale {
			details := map[string]any{"lockPath": lockPath}
			if parseErr == nil {
				details["holderPid"] = existing.PID
				details["holderHost"] = existing.Hostname
				details["createdAt"] = existing.CreatedAt
				details["command"] = existing.Command
			}
			return nil, errs.New(errs.ErrLockBusy, "another git-syspec process holds the lock; retry later or use --force-unlock if stale").
				WithDetails(details)
		}

		_ = staleReason
		if rmErr := os.Remove(lockPath); rmErr != nil && !os.IsNotExist(rmErr) {
			return nil, errs.Wrap(errs.ErrLockBusy, "failed removing stale lock file", rmErr)
		}
		recovered = true
	}

	return nil, errs.New(errs.ErrLockBusy, "lock contention persisted after stale recovery attempt").
		WithDetails(map[string]any{"lockPath": lockPath})
}

func readExistingLock(lockPath string) (Metadata, os.FileInfo, error) {
	info, statErr := os.Stat(lockPath)
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return Metadata{}, info, err
	}
	var m Metadata
	if err := json.Unmarshal(raw, &m); err != nil {
		return Metadata{}, info, err
	}
	return m, info, statErr
}

// Release removes the lock file.
func (l *FileLock) Release() error {
	if l == nil || l.Path == "" {
		return nil
	}
	err := os.Remove(l.Path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
