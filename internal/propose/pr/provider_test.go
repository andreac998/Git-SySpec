package pr

import "testing"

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
