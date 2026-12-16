package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/config"
	"github.com/andreac998/Git-SySpec/internal/drift"
	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/propose"
)

func TestHumanRendererNoANSIAndReadableOutput(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	var stdout, stderr bytes.Buffer
	rep := &drift.Report{
		Mode:            "remote",
		PinnedRef:       "main",
		ResolvedCommit:  "a87df1bf314bc1c47cb0ad1b5a343cd06a6bba5f",
		UpdateAvailable: true,
		UpstreamLatest:  "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Specs: []drift.SpecDriftItem{
			{
				SpecPath:  "specs/00-architecture.md",
				Status:    errs.StatusAligned,
				CommitSHA: "6d0cdae3412af6536a3c878365a2707508e29536",
				Branch:    "feat/architecture",
			},
			{
				SpecPath:     "specs/06-v02-ergonomics-pr.md",
				Status:       errs.StatusSpecDrift,
				Signals:      []string{errs.StatusCodeShifted},
				ShiftedFiles: []string{"internal/cli/human.go"},
			},
			{
				SpecPath: "specs/11-v06-onboarding.md",
				Status:   errs.StatusUnknown,
			},
			{
				SpecPath: "specs/19-v06-lifecycle.md",
				Status:   errs.StatusBuilding,
				Building: &config.BuildingInfo{Assignee: "Andrea", Branch: "feat/lifecycle", Note: "WIP"},
			},
		},
		OpenProposals: []drift.OpenProposal{
			{SpecPath: "specs/07-v03-distribution.md", Branch: "syspec/specs-07-new", Source: "branch+patch"},
		},
	}

	code := WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "drift",
		OK:       true,
		ExitCode: errs.ExitOK,
		Warnings: []errs.Warning{{Code: errs.WarnDetachedHead, Message: "HEAD is detached"}},
		Data:     rep,
	})
	if code != 0 {
		t.Fatalf("unexpected exit code %d", code)
	}
	out := stdout.String()
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("non-TTY / NO_COLOR output must not contain ANSI escape codes: %q", out)
	}
	for _, want := range []string{"SPEC PATH", "ALIGNED", "branch feat/architecture", "SPEC_DRIFT", "UNKNOWN", "BUILDING", "by Andrea", "Open Proposals:", "syspec/specs-07-new"} {
		if !strings.Contains(out, want) {
			t.Fatalf("human drift output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(stderr.String(), "warning [DETACHED_HEAD]") {
		t.Fatalf("expected warning on stderr, got %q", stderr.String())
	}

	// Test propose human output
	stdout.Reset()
	stderr.Reset()
	WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "propose",
		OK:       true,
		ExitCode: errs.ExitOK,
		Data: &propose.Result{
			Action:     "created",
			Mode:       "remote",
			SpecPath:   "specs/06-v02-ergonomics-pr.md",
			Branch:     "syspec/specs-06-new",
			CommitSHA:  "1234567890abcdef",
			Pushed:     true,
			PRCreated:  true,
			PRProvider: "github",
			PRURL:      "https://github.com/andreac998/Git-SySpec-specs/pull/1",
		},
	})
	if !strings.Contains(stdout.String(), "https://github.com/andreac998/Git-SySpec-specs/pull/1") {
		t.Fatalf("human propose output missing PR URL:\n%s", stdout.String())
	}

	// Test sync and prune human output
	stdout.Reset()
	stderr.Reset()
	WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "sync",
		OK:       true,
		ExitCode: errs.ExitOK,
		Data: &SyncResult{
			Mode:           "remote",
			PinnedRef:      "main",
			PreviousCommit: "1111111111111111",
			ResolvedCommit: "2222222222222222",
			Updated:        true,
			Staged:         true,
			ConfigDirty:    true,
			Pruned: &drift.PruneResult{
				Removed: []drift.PruneEntry{{Branch: "syspec/old-merged", Reason: "merged"}},
				Kept:    []drift.PruneEntry{{Branch: "syspec/still-open", Reason: "open"}},
			},
		},
	})
	if !strings.Contains(stdout.String(), "git-syspec sync:") || !strings.Contains(stdout.String(), "1 removed, 1 kept") {
		t.Fatalf("human sync output invalid:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "prune",
		OK:       true,
		ExitCode: errs.ExitOK,
		Data: &drift.PruneResult{
			DryRun:  true,
			Removed: []drift.PruneEntry{{Branch: "syspec/old-merged", Reason: "merged"}},
			Kept:    []drift.PruneEntry{{Branch: "syspec/still-open", Reason: "open"}},
		},
	})
	if !strings.Contains(stdout.String(), "dry-run") || !strings.Contains(stdout.String(), "syspec/old-merged") {
		t.Fatalf("human prune output invalid:\n%s", stdout.String())
	}

	// Test start human output
	stdout.Reset()
	stderr.Reset()
	WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "start",
		OK:       true,
		ExitCode: errs.ExitOK,
		Data: &drift.StartResult{
			SpecPath: "specs/19-v06-lifecycle.md",
			Action:   "started",
			Status:   errs.StatusBuilding,
			Building: &config.BuildingInfo{Assignee: "Andrea", Branch: "main", StartedAt: "2026-12-14T22:00:00Z"},
		},
	})
	if !strings.Contains(stdout.String(), "BUILDING") || !strings.Contains(stdout.String(), "Andrea") {
		t.Fatalf("human start output invalid:\n%s", stdout.String())
	}

	// Test mark human output includes branch
	stdout.Reset()
	stderr.Reset()
	WriteResponse(&stdout, &stderr, false, Envelope{
		Command:  "mark",
		OK:       true,
		ExitCode: errs.ExitOK,
		Data: &drift.MarkResult{
			SpecPath:   "specs/00-architecture.md",
			SpecSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			CommitSHA:  "6d0cdae3412af6536a3c878365a2707508e29536",
			Branch:     "feat/architecture",
			Staged:     true,
		},
	})
	if !strings.Contains(stdout.String(), "branch:") || !strings.Contains(stdout.String(), "feat/architecture") {
		t.Fatalf("human mark output missing branch:\n%s", stdout.String())
	}
}
