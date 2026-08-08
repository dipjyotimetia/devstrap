package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsUnknownFieldsAndDuplicates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "devstrap.toml")
	contents := `version = 1
[homebrew]
formulae = ["git", "git"]
unknown = true
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestLoadResolvesProfilesWithDeepMapMergeAndListUnion(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, ".devstrap", "profiles")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "base.toml"), []byte(`[homebrew]
formulae = ["git", "curl"]
[mise.tools]
go = "1.26"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(path, []byte(`version = 1
profiles = ["base"]
[homebrew]
formulae = ["curl", "jq"]
[mise.tools]
node = "stable"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(cfg.Homebrew.Formulae, ","), "git,curl,jq"; got != want {
		t.Fatalf("formulae = %q, want %q", got, want)
	}
	if got := cfg.Mise.Tools["go"]; got != "1.26" {
		t.Fatalf("go version = %q", got)
	}
	if got := cfg.Mise.Tools["node"]; got != "stable" {
		t.Fatalf("node version = %q", got)
	}
}

func TestLoadRejectsProfileCycles(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, ".devstrap", "profiles")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "a.toml"), []byte(`profiles = ["b"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "b.toml"), []byte(`profiles = ["a"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(path, []byte(`version = 1
profiles = ["a"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

func TestEveryStarterTemplateIsStrictlyLoadable(t *testing.T) {
	dir := t.TempDir()
	for _, template := range Templates() {
		path := filepath.Join(dir, template.Name+".toml")
		if err := os.WriteFile(path, []byte(template.TOML), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err != nil {
			t.Fatalf("%s: %v", template.Name, err)
		}
	}
}
