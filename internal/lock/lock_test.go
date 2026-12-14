package lock

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestLockBusyAndStaleRecovery(t *testing.T) {
	dir := t.TempDir()
	lp := filepath.Join(dir, "syspec.lock")

	// 1. Acquire active lock -> second acquire must fail with LOCK_BUSY
	l1, err := Acquire(lp, "test1", false, 5*time.Minute)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	defer l1.Release()

	_, err = Acquire(lp, "test2", false, 5*time.Minute)
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrLockBusy {
		t.Fatalf("expected LOCK_BUSY, got %v", err)
	}

	// 2. Force unlock recovers immediately
	l2, err := Acquire(lp, "test3", true, 5*time.Minute)
	if err != nil {
		t.Fatalf("force-unlock acquire failed: %v", err)
	}
	if !l2.Recovered {
		t.Fatalf("expected Recovered=true on force-unlock")
	}
	l2.Release()

	// 3. Stale expired TTL lock is recovered automatically
	host, _ := os.Hostname()
	staleMeta := Metadata{
		PID:       os.Getpid(),
		Hostname:  host,
		CreatedAt: time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339),
		Command:   "crashed-cmd",
	}
	raw, _ := json.Marshal(staleMeta)
	if err := os.WriteFile(lp, raw, 0600); err != nil {
		t.Fatal(err)
	}
	l3, err := Acquire(lp, "test4", false, 5*time.Minute)
	if err != nil {
		t.Fatalf("stale TTL recovery failed: %v", err)
	}
	if !l3.Recovered {
		t.Fatalf("expected STALE_LOCK_RECOVERED signal")
	}
	l3.Release()

	// 4. Dead PID on same host is recovered automatically
	deadMeta := Metadata{
		PID:       999999,
		Hostname:  host,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Command:   "killed-cmd",
	}
	rawDead, _ := json.Marshal(deadMeta)
	if err := os.WriteFile(lp, rawDead, 0600); err != nil {
		t.Fatal(err)
	}
	l4, err := Acquire(lp, "test5", false, 5*time.Minute)
	if err != nil {
		t.Fatalf("dead PID stale recovery failed: %v", err)
	}
	if !l4.Recovered {
		t.Fatalf("expected Recovered=true for dead PID")
	}
	l4.Release()
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".syspec.json")

	if err := WriteFileAtomic(target, []byte(`{"v":1}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(target, []byte(`{"v":2}`), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"v":2}` {
		t.Fatalf("got %q, want %q", string(got), `{"v":2}`)
	}
}
