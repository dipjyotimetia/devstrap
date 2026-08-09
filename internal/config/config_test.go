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
	if got, want := strings.Join(cfg.Profiles, ","), "base"; got != want {
		t.Fatalf("profiles = %q, want %q", got, want)
	}
}

func TestLoadAcceptsCanonicalNestedPackageBlocks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "devstrap.toml")
	contents := `version = 1
[homebrew.formulae]
packages = ["git", "jq"]

[homebrew.casks]
packages = ["visual-studio-code"]

[vscode.extensions]
packages = ["golang.go"]

[github]
cli = true
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(cfg.Homebrew.Formulae, ","), "git,jq"; got != want {
		t.Fatalf("formulae = %q, want %q", got, want)
	}
	if got, want := strings.Join(cfg.Homebrew.Casks, ","), "visual-studio-code"; got != want {
		t.Fatalf("casks = %q, want %q", got, want)
	}
	if got, want := strings.Join(cfg.VSCode.Extensions, ","), "golang.go"; got != want {
		t.Fatalf("extensions = %q, want %q", got, want)
	}
	if cfg.GitHub.CLI == nil || !*cfg.GitHub.CLI {
		t.Fatalf("github cli setting = %#v, want true", cfg.GitHub.CLI)
	}
}

func TestLoadAcceptsShowHiddenFilesAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(path, []byte("version = 1\n[macos]\nshow_hidden_files = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MacOS.FinderShowAllFiles == nil || !*cfg.MacOS.FinderShowAllFiles {
		t.Fatalf("finder hidden-files state = %#v, want true", cfg.MacOS.FinderShowAllFiles)
	}
}

func TestLoadAcceptsTypedZshShellConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devstrap.toml")
	contents := `version = 1
[shell.zsh]
path = ["$HOME/.local/bin", "/opt/homebrew/opt/libpq/bin"]
integrations = ["mise", "fzf", "direnv", "zoxide", "completion"]
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(cfg.Shell.Zsh.Path, ","), "$HOME/.local/bin,/opt/homebrew/opt/libpq/bin"; got != want {
		t.Fatalf("zsh path = %q, want %q", got, want)
	}
	if got, want := strings.Join(cfg.Shell.Zsh.Integrations, ","), "mise,fzf,direnv,zoxide,completion"; got != want {
		t.Fatalf("zsh integrations = %q, want %q", got, want)
	}
}

func TestLoadRejectsUnsafeZshShellConfig(t *testing.T) {
	for name, contents := range map[string]string{
		"unknown integration":   "version = 1\n[shell.zsh]\nintegrations = [\"mise\", \"eval $(unsafe)\"]\n",
		"unsafe path":           "version = 1\n[shell.zsh]\npath = [\"$HOME/bin; rm -rf /\"]\n",
		"duplicate integration": "version = 1\n[shell.zsh]\nintegrations = [\"mise\", \"mise\"]\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "devstrap.toml")
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("Load() error = nil, want validation failure")
			}
		})
	}
}

func TestLoadRejectsAmbiguousShowHiddenFilesAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(path, []byte("version = 1\n[macos]\nshow_hidden_files = true\nfinder_show_all_files = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "ambiguous macOS setting") {
		t.Fatalf("expected alias ambiguity error, got %v", err)
	}
}

func TestStarterTemplatesUseValidCanonicalConfiguration(t *testing.T) {
	dir := t.TempDir()
	for _, template := range Templates() {
		path := filepath.Join(dir, template.Name+".toml")
		if err := os.WriteFile(path, []byte(template.TOML), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err != nil {
			t.Fatalf("template %q is invalid: %v", template.Name, err)
		}
	}
}

func TestLoadSupportsExpandedGitAndTypedSSHHosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devstrap.toml")
	contents := `version = 1
[git]
user_name = "Example Developer"
user_email = "example@example.test"
fetch_prune = true
excludes_file = "~/.config/git/ignore"

[[ssh.hosts]]
host = "*"
identity_file = "~/.ssh/id_ed25519"
add_keys_to_agent = true
use_keychain = true
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Git.UserEmail == nil || *cfg.Git.UserEmail != "example@example.test" || cfg.Git.FetchPrune == nil || !*cfg.Git.FetchPrune {
		t.Fatalf("git config = %#v", cfg.Git)
	}
	if len(cfg.SSH.Hosts) != 1 || cfg.SSH.Hosts[0].Host != "*" || cfg.SSH.Hosts[0].IdentityFile == nil {
		t.Fatalf("ssh config = %#v", cfg.SSH)
	}
}

func TestLoadMergesSSHHostsBySelectorAcrossProfiles(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, ".devstrap", "profiles")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "base.toml"), []byte(`[[ssh.hosts]]
host = "*"
add_keys_to_agent = true
`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(path, []byte(`version = 1
[profile]
extends = ["base"]
[[ssh.hosts]]
host = "*"
use_keychain = true
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	host := cfg.SSH.Hosts[0]
	if host.AddKeysToAgent == nil || !*host.AddKeysToAgent || host.UseKeychain == nil || !*host.UseKeychain {
		t.Fatalf("merged ssh host = %#v", host)
	}
}

func TestLoadRejectsUnsafeSSHHostConfiguration(t *testing.T) {
	for name, contents := range map[string]string{
		"pattern":    "version = 1\n[[ssh.hosts]]\nhost = \"*.example.test\"\n",
		"unknown":    "version = 1\n[[ssh.hosts]]\nhost = \"*\"\nproxy_command = \"bad\"\n",
		"duplicate":  "version = 1\n[[ssh.hosts]]\nhost = \"*\"\n[[ssh.hosts]]\nhost = \"*\"\n",
		"whitespace": "version = 1\n[[ssh.hosts]]\nhost = \"*\"\nidentity_file = \"~/.ssh/my key\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "devstrap.toml")
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("Load() error = nil")
			}
		})
	}
}

func TestLoadRejectsUnknownCanonicalPackageField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "devstrap.toml")
	contents := `version = 1
[homebrew.formulae]
packages = ["git"]
source = "custom"
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "homebrew.formulae.source") {
		t.Fatalf("expected unknown canonical field error, got %v", err)
	}
}

func TestLoadResolvesProfileExtendsAndRetainsProfileName(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, ".devstrap", "profiles")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "base.toml"), []byte(`[homebrew.formulae]
packages = ["git"]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(path, []byte(`version = 1
[profile]
name = "go-engineer"
extends = ["base"]

[homebrew.formulae]
packages = ["golangci-lint"]
`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profile.Name != "go-engineer" {
		t.Fatalf("profile name = %q", cfg.Profile.Name)
	}
	if got, want := strings.Join(cfg.Homebrew.Formulae, ","), "git,golangci-lint"; got != want {
		t.Fatalf("formulae = %q, want %q", got, want)
	}
}

func TestLoadRejectsMixedLegacyAndCanonicalPackageRepresentationsAcrossProfiles(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, ".devstrap", "profiles")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "base.toml"), []byte(`[homebrew]
formulae = ["git"]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(path, []byte(`version = 1
profiles = ["base"]
[homebrew.formulae]
packages = ["jq"]
`), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "ambiguous package representation") {
		t.Fatalf("expected mixed-representation error, got %v", err)
	}
}

func TestDiscoverPrefersCanonicalProjectAndUserLocations(t *testing.T) {
	dir := t.TempDir()
	var err error
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldwd) })
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))

	explicit := filepath.Join(dir, "explicit.toml")
	writeConfigFile(t, explicit)
	if got, err := Discover(explicit); err != nil || got != explicit {
		t.Fatalf("explicit config = %q, %v", got, err)
	}

	project := filepath.Join(dir, "devstrap.toml")
	hiddenProject := filepath.Join(dir, ".devstrap.toml")
	userConfig := filepath.Join(home, ".config", "devstrap", "devstrap.toml")
	writeConfigFile(t, project)
	writeConfigFile(t, hiddenProject)
	writeConfigFile(t, userConfig)
	if got, err := Discover(""); err != nil || got != project {
		t.Fatalf("project config = %q, %v", got, err)
	}
	if err := os.Remove(project); err != nil {
		t.Fatal(err)
	}
	if got, err := Discover(""); err != nil || got != hiddenProject {
		t.Fatalf("hidden project config = %q, %v", got, err)
	}
	if err := os.Remove(hiddenProject); err != nil {
		t.Fatal(err)
	}
	if got, err := Discover(""); err != nil || got != userConfig {
		t.Fatalf("user config = %q, %v", got, err)
	}
}

func writeConfigFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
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
