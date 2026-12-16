package config

import (
	"os"
	"testing"

	"github.com/andreac998/Git-SySpec/internal/canon"
	"github.com/andreac998/Git-SySpec/internal/errs"
)

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()

	// CONFIG_NOT_FOUND
	_, err := Load(dir)
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrConfigNotFound {
		t.Fatalf("expected CONFIG_NOT_FOUND, got %v", err)
	}

	// CONFIG_CORRUPTED with Git conflict markers
	conflict := "<<<<<<< HEAD\n{\"schemaVersion\":1}\n=======\n{\"schemaVersion\":1}\n>>>>>>> branch\n"
	if err := os.WriteFile(Path(dir), []byte(conflict), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = Load(dir)
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrConfigCorrupted {
		t.Fatalf("expected CONFIG_CORRUPTED for merge conflict markers, got %v", err)
	}

	// UNSUPPORTED_SCHEMA_VERSION
	if err := os.WriteFile(Path(dir), []byte(`{"schemaVersion":99,"specs":{"mode":"remote"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = Load(dir)
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrUnsupportedSchemaVersion {
		t.Fatalf("expected UNSUPPORTED_SCHEMA_VERSION, got %v", err)
	}
}

func TestSaveDeterministicOrderAndResolve(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{
		SchemaVersion: CurrentSchemaVersion,
		Specs: SpecsConfig{
			Mode:    ModeRemote,
			URL:     "https://github.com/org/specs.git",
			Filters: canon.DefaultFilterRules(),
		},
		Mappings: []Mapping{
			{SpecPath: "specs/z.md", SpecSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{SpecPath: "specs/a.md", SpecSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{SpecPath: "specs/b.md", SpecSHA256: "bbbbbbb111111111111111111111111111111111111111111111111111111111"},
		},
	}
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Mappings[0].SpecPath != "specs/a.md" || loaded.Mappings[2].SpecPath != "specs/z.md" {
		t.Fatalf("mappings were not sorted deterministically: %+v", loaded.Mappings)
	}

	cands := make([]SpecCandidate, len(loaded.Mappings))
	for i, m := range loaded.Mappings {
		cands[i] = SpecCandidate{SpecPath: m.SpecPath, SpecSHA256: m.SpecSHA256}
	}

	// Exact path resolves unambiguously even when SHA is shared
	got, err := ResolveSpec(cands, "specs/a.md", "")
	if err != nil || got.SpecPath != "specs/a.md" {
		t.Fatalf("expected specs/a.md, got %+v err=%v", got, err)
	}

	// Duplicate SHA-256 must fail with AMBIGUOUS_SPEC
	_, err = ResolveSpec(cands, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "")
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrAmbiguousSpec {
		t.Fatalf("expected AMBIGUOUS_SPEC, got %v", err)
	}

	// Unique SHA prefix resolves cleanly
	got, err = ResolveSpec(cands, "bbbbbbb1", "")
	if err != nil || got.SpecPath != "specs/b.md" {
		t.Fatalf("expected specs/b.md via prefix, got %+v err=%v", got, err)
	}

	// Unknown spec fails with SPEC_NOT_FOUND
	_, err = ResolveSpec(cands, "specs/missing.md", "")
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrSpecNotFound {
		t.Fatalf("expected SPEC_NOT_FOUND, got %v", err)
	}
}

func TestResolveSpecShortNamesFailClosed(t *testing.T) {
	cands := []SpecCandidate{
		{SpecPath: "specs/auth/oauth2.md", SpecSHA256: "1111111111111111111111111111111111111111111111111111111111111111", Kind: SpecKindFile},
		{SpecPath: "specs/v1/billing.md", SpecSHA256: "2222222222222222222222222222222222222222222222222222222222222222", Kind: SpecKindFile},
		{SpecPath: "specs/v2/billing.md", SpecSHA256: "3333333333333333333333333333333333333333333333333333333333333333", Kind: SpecKindFile},
		{SpecPath: "specs/bundle/", SpecSHA256: "4444444444444444444444444444444444444444444444444444444444444444", Kind: SpecKindDir},
	}

	// Unique suffix with directory boundary
	got, err := ResolveSpec(cands, "auth/oauth2.md", "")
	if err != nil || got.SpecPath != "specs/auth/oauth2.md" {
		t.Fatalf("expected auth/oauth2.md to resolve, got %+v err=%v", got, err)
	}
	// Unique basename with extension
	got, err = ResolveSpec(cands, "oauth2.md", "")
	if err != nil || got.SpecPath != "specs/auth/oauth2.md" {
		t.Fatalf("expected oauth2.md to resolve, got %+v err=%v", got, err)
	}
	// Unique stem without extension
	got, err = ResolveSpec(cands, "oauth2", "")
	if err != nil || got.SpecPath != "specs/auth/oauth2.md" {
		t.Fatalf("expected oauth2 stem to resolve, got %+v err=%v", got, err)
	}
	// Unique directory short name
	got, err = ResolveSpec(cands, "bundle", "")
	if err != nil || got.SpecPath != "specs/bundle/" {
		t.Fatalf("expected bundle dir to resolve, got %+v err=%v", got, err)
	}

	// Partial non-boundary suffix must NOT match ("uth/oauth2.md" != "auth/oauth2.md")
	_, err = ResolveSpec(cands, "uth/oauth2.md", "")
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.ErrSpecNotFound {
		t.Fatalf("expected SPEC_NOT_FOUND for non-boundary suffix, got %v", err)
	}

	// Ambiguous basename and stem MUST fail closed with AMBIGUOUS_SPEC
	for _, q := range []string{"billing.md", "billing"} {
		_, err = ResolveSpec(cands, q, "")
		ae, ok = errs.As(err)
		if !ok || ae.Code != errs.ErrAmbiguousSpec {
			t.Fatalf("expected AMBIGUOUS_SPEC for %q, got %v", q, err)
		}
	}

	// Disambiguated suffix succeeds
	got, err = ResolveSpec(cands, "v2/billing.md", "")
	if err != nil || got.SpecPath != "specs/v2/billing.md" {
		t.Fatalf("expected v2/billing.md to resolve, got %+v err=%v", got, err)
	}

	// Traversal query still fails with PATH_OUT_OF_BOUNDS
	_, err = ResolveSpec(cands, "../oauth2.md", "")
	ae, ok = errs.As(err)
	if !ok || ae.Code != errs.ErrPathOutOfBounds {
		t.Fatalf("expected PATH_OUT_OF_BOUNDS, got %v", err)
	}
}
