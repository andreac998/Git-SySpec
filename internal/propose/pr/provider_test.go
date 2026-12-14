package pr

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestParseRemoteHostAndSlug(t *testing.T) {
	cases := []struct {
		raw      string
		wantHost string
		wantSlug string
		wantOK   bool
	}{
		{"https://github.com/andreac998/Git-SySpec-specs.git", "github.com", "andreac998/Git-SySpec-specs", true},
		{"https://github.com/andreac998/Git-SySpec-specs", "github.com", "andreac998/Git-SySpec-specs", true},
		{"git@github.com:andreac998/Git-SySpec-specs.git", "github.com", "andreac998/Git-SySpec-specs", true},
		{"ssh://git@gitlab.com/group/sub/specs.git", "gitlab.com", "group/sub/specs", true},
		{"C:/local/specs.git", "", "", false},
	}

	for _, tc := range cases {
		h, s, ok := ParseRemoteHostAndSlug(tc.raw)
		if ok != tc.wantOK || h != tc.wantHost || s != tc.wantSlug {
			t.Errorf("ParseRemoteHostAndSlug(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.raw, h, s, ok, tc.wantHost, tc.wantSlug, tc.wantOK)
		}
	}
}

func TestProviderMatchingAndManualURL(t *testing.T) {
	gh := NewGitHubProvider()
	gl := NewGitLabProvider()

	if !gh.Matches("github.com") || gh.Matches("gitlab.com") {
		t.Fatalf("GitHubProvider host matching failed")
	}
	if !gl.Matches("gitlab.com") || !gl.Matches("gitlab.internal.corp") || gl.Matches("github.com") {
		t.Fatalf("GitLabProvider host matching failed")
	}

	url := gh.ManualCompareURL(Request{
		Host:       "github.com",
		RepoSlug:   "andreac998/Git-SySpec-specs",
		BaseBranch: "main",
		Branch:     "syspec/specs-06-new",
	})
	want := "https://github.com/andreac998/Git-SySpec-specs/compare/main...syspec/specs-06-new?expand=1"
	if url != want {
		t.Fatalf("got %q, want %q", url, want)
	}
}

func TestGitHubProviderMockCLI(t *testing.T) {
	dir := t.TempDir()
	var mockCreateBin, mockUpdateBin, mockAuthFailBin string

	if runtime.GOOS == "windows" {
		mockCreateBin = filepath.Join(dir, "gh-create.cmd")
		_ = os.WriteFile(mockCreateBin, []byte("@echo off\r\nif \"%2\"==\"list\" (echo [] & exit /b 0)\r\necho https://github.com/org/repo/pull/42\r\n"), 0755)

		mockUpdateBin = filepath.Join(dir, "gh-update.cmd")
		_ = os.WriteFile(mockUpdateBin, []byte("@echo off\r\nif \"%2\"==\"list\" (echo [{\"number\":7,\"url\":\"https://github.com/org/repo/pull/7\"}] & exit /b 0)\r\nexit /b 0\r\n"), 0755)

		mockAuthFailBin = filepath.Join(dir, "gh-auth.cmd")
		_ = os.WriteFile(mockAuthFailBin, []byte("@echo off\r\necho You are not logged into any GitHub hosts 1>&2\r\nexit /b 1\r\n"), 0755)
	} else {
		mockCreateBin = filepath.Join(dir, "gh-create.sh")
		_ = os.WriteFile(mockCreateBin, []byte("#!/bin/sh\nif [ \"$2\" = \"list\" ]; then echo '[]'; exit 0; fi\necho 'https://github.com/org/repo/pull/42'\n"), 0755)

		mockUpdateBin = filepath.Join(dir, "gh-update.sh")
		_ = os.WriteFile(mockUpdateBin, []byte("#!/bin/sh\nif [ \"$2\" = \"list\" ]; then echo '[{\"number\":7,\"url\":\"https://github.com/org/repo/pull/7\"}]'; exit 0; fi\nexit 0\n"), 0755)

		mockAuthFailBin = filepath.Join(dir, "gh-auth.sh")
		_ = os.WriteFile(mockAuthFailBin, []byte("#!/bin/sh\necho 'You are not logged into any GitHub hosts' >&2\nexit 1\n"), 0755)
	}

	req := Request{
		Host:       "github.com",
		RepoSlug:   "org/repo",
		Branch:     "syspec/test-new",
		BaseBranch: "main",
		Title:      "test PR",
		Body:       "body",
		Timeout:    10 * time.Second,
	}

	// 1. Create new PR
	pCreate := &GitHubProvider{Bin: mockCreateBin}
	resp, err := pCreate.CreateOrUpdate(context.Background(), req)
	if err != nil || !resp.Created || resp.Number != 42 || resp.URL != "https://github.com/org/repo/pull/42" {
		t.Fatalf("mock PR create failed: resp=%+v err=%v", resp, err)
	}

	// 2. Idempotent update when PR already exists
	pUpdate := &GitHubProvider{Bin: mockUpdateBin}
	resp, err = pUpdate.CreateOrUpdate(context.Background(), req)
	if err != nil || resp.Created || !resp.Updated || resp.Number != 7 {
		t.Fatalf("mock PR update failed: resp=%+v err=%v", resp, err)
	}

	// 3. Auth failure classifies as AUTH_REQUIRED
	pAuth := &GitHubProvider{Bin: mockAuthFailBin}
	_, err = pAuth.CreateOrUpdate(context.Background(), req)
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrAuthRequired {
		t.Fatalf("expected AUTH_REQUIRED, got %v", err)
	}
}
