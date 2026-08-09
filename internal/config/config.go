// Package config loads and validates the strictly-versioned Devstrap TOML file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const Version = 1

type Config struct {
	Version  int      `toml:"version"`
	Profiles []string `toml:"profiles"`
	Profile  Profile  `toml:"profile"`
	Homebrew Homebrew `toml:"homebrew"`
	Mise     Mise     `toml:"mise"`
	Git      Git      `toml:"git"`
	GitHub   GitHub   `toml:"github"`
	SSH      SSH      `toml:"ssh"`
	VSCode   VSCode   `toml:"vscode"`
	MacOS    MacOS    `toml:"macos"`
	Shell    Shell    `toml:"shell"`
}
type Profile struct {
	Name    string   `toml:"name"`
	Extends []string `toml:"extends"`
}
type Homebrew struct {
	Formulae []string `toml:"formulae"`
	Casks    []string `toml:"casks"`
}
type Mise struct {
	Tools map[string]string `toml:"tools"`
}
type Git struct {
	DefaultBranch *string `toml:"default_branch"`
	AutoCRLF      *string `toml:"autocrlf"`
	PullRebase    *bool   `toml:"pull_rebase"`
	UserName      *string `toml:"user_name"`
	UserEmail     *string `toml:"user_email"`
	FetchPrune    *bool   `toml:"fetch_prune"`
	ExcludesFile  *string `toml:"excludes_file"`
}
type GitHub struct {
	CLI      *bool `toml:"cli"`
	Required *bool `toml:"required"`
}

// SSH declares the small, typed subset of OpenSSH client configuration that
// Devstrap may place inside its own managed block.
type SSH struct {
	Hosts []SSHHost `toml:"hosts"`
}

type SSHHost struct {
	Host           string  `toml:"host"`
	Hostname       *string `toml:"hostname"`
	User           *string `toml:"user"`
	Port           *int    `toml:"port"`
	IdentityFile   *string `toml:"identity_file"`
	IdentitiesOnly *bool   `toml:"identities_only"`
	AddKeysToAgent *bool   `toml:"add_keys_to_agent"`
	UseKeychain    *bool   `toml:"use_keychain"`
}
type VSCode struct {
	Install    *bool    `toml:"install"`
	Extensions []string `toml:"extensions"`
}
type MacOS struct {
	FinderShowAllFiles *bool   `toml:"finder_show_all_files"`
	DockAutohide       *bool   `toml:"dock_autohide"`
	ScreenshotLocation *string `toml:"screenshot_location"`
	KeyRepeat          *int    `toml:"key_repeat"`
	TrackpadTapToClick *bool   `toml:"trackpad_tap_to_click"`
}
type Shell struct {
	Zsh Zsh `toml:"zsh"`
}
type Zsh struct {
	Path         []string `toml:"path"`
	Integrations []string `toml:"integrations"`
}

// Discover finds configuration in command-line, project, user, XDG, then macOS user locations.
func Discover(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("config %q: %w", explicit, err)
		}
		return explicit, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	for _, candidate := range []string{
		filepath.Join(cwd, "devstrap.toml"),
		filepath.Join(cwd, ".devstrap.toml"),
		filepath.Join(home, ".config", "devstrap", "devstrap.toml"),
		filepath.Join(xdg, "devstrap", "config.toml"),
		filepath.Join(home, "Library", "Application Support", "devstrap", "config.toml"),
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", errors.New("no devstrap configuration found (create devstrap.toml or run devstrap init)")
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var root map[string]any
	if _, err := toml.Decode(string(data), &root); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	resolved, err := resolve(path, root, nil, map[string]bool{}, true)
	if err != nil {
		return Config{}, err
	}
	if err := normalizePackageRepresentations(resolved); err != nil {
		return Config{}, err
	}
	if err := normalizeMacOSAliases(resolved); err != nil {
		return Config{}, err
	}
	var encoded bytes.Buffer
	if err := toml.NewEncoder(&encoded).Encode(resolved); err != nil {
		return Config{}, err
	}
	var cfg Config
	metadata, err := toml.Decode(encoded.String(), &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if undecoded := metadata.Undecoded(); len(undecoded) > 0 {
		return Config{}, fmt.Errorf("unknown configuration field(s): %s", joinKeys(undecoded))
	}
	if cfg.Version != Version {
		return Config{}, fmt.Errorf("unsupported config version %d (expected %d)", cfg.Version, Version)
	}
	if err := validate(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func resolve(configPath string, raw map[string]any, stack []string, visiting map[string]bool, root bool) (map[string]any, error) {
	if err := validateRaw(raw); err != nil {
		return nil, err
	}
	result := map[string]any{}
	profiles, err := requestedProfiles(raw)
	if err != nil {
		return nil, err
	}
	for _, name := range profiles {
		if visiting[name] {
			return nil, fmt.Errorf("profile cycle: %s", strings.Join(append(stack, name), " -> "))
		}
		visiting[name] = true
		profilePath := filepath.Join(filepath.Dir(configPath), ".devstrap", "profiles", name+".toml")
		data, err := os.ReadFile(profilePath)
		if err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		var profile map[string]any
		if _, err := toml.Decode(string(data), &profile); err != nil {
			return nil, fmt.Errorf("parse profile %q: %w", name, err)
		}
		child, err := resolve(configPath, profile, append(stack, name), visiting, false)
		if err != nil {
			return nil, err
		}
		if err := merge(result, child); err != nil {
			return nil, err
		}
		delete(visiting, name)
	}
	current := cloneMap(raw)
	if !root {
		delete(current, "profiles")
		delete(current, "profile")
	}
	if err := merge(result, current); err != nil {
		return nil, err
	}
	return result, nil
}

func requestedProfiles(raw map[string]any) ([]string, error) {
	profiles, err := stringList(raw["profiles"], "profiles")
	if err != nil {
		return nil, err
	}
	profile, ok := raw["profile"].(map[string]any)
	if !ok || profile == nil {
		return profiles, nil
	}
	extends, err := stringList(profile["extends"], "profile.extends")
	if err != nil {
		return nil, err
	}
	return unique(append(profiles, extends...)), nil
}

func cloneMap(src map[string]any) map[string]any {
	dst := map[string]any{}
	for k, v := range src {
		if m, ok := v.(map[string]any); ok {
			dst[k] = cloneMap(m)
		} else {
			dst[k] = v
		}
	}
	return dst
}
func merge(dst, src map[string]any) error {
	for k, value := range src {
		existing, exists := dst[k]
		if k == "hosts" {
			if hosts, ok := sshHostTables(value); ok {
				merged, err := mergeSSHHosts(existing, hosts)
				if err != nil {
					return err
				}
				dst[k] = merged
				continue
			}
		}
		if sourceMap, ok := value.(map[string]any); ok {
			target, ok := existing.(map[string]any)
			if !ok {
				if exists && packageRepresentationConflict(k, existing, value) {
					return fmt.Errorf("ambiguous package representation for %s", k)
				}
				target = map[string]any{}
				dst[k] = target
			}
			if err := merge(target, sourceMap); err != nil {
				return err
			}
			continue
		}
		if values, ok := stringsOf(value); ok {
			if exists && packageRepresentationConflict(k, existing, value) {
				return fmt.Errorf("ambiguous package representation for %s", k)
			}
			existingValues, _ := stringsOf(existing)
			dst[k] = unique(append(existingValues, values...))
			continue
		}
		dst[k] = value
	}
	return nil
}

func sshHostTables(value any) ([]map[string]any, bool) {
	if value == nil {
		return nil, true
	}
	switch hosts := value.(type) {
	case []map[string]any:
		return hosts, true
	case []any:
		result := make([]map[string]any, 0, len(hosts))
		for _, host := range hosts {
			table, ok := host.(map[string]any)
			if !ok {
				return nil, false
			}
			result = append(result, table)
		}
		return result, true
	default:
		return nil, false
	}
}

func validateSSHHostTables(value any) error {
	if value == nil {
		return nil
	}
	if _, ok := sshHostTables(value); !ok {
		return fmt.Errorf("configuration field ssh.hosts must be an array of tables")
	}
	return nil
}

func mergeSSHHosts(existing any, child []map[string]any) ([]map[string]any, error) {
	parents, ok := sshHostTables(existing)
	if !ok {
		return nil, fmt.Errorf("configuration field ssh.hosts must be an array of tables")
	}
	result := make([]map[string]any, 0, len(parents)+len(child))
	positions := make(map[string]int, len(parents)+len(child))
	for _, host := range parents {
		name, _ := host["host"].(string)
		if name == "" {
			return nil, fmt.Errorf("ssh host must define host")
		}
		if _, exists := positions[name]; exists {
			return nil, fmt.Errorf("duplicate ssh host %q", name)
		}
		positions[name] = len(result)
		result = append(result, cloneMap(host))
	}
	childSeen := make(map[string]bool, len(child))
	for _, host := range child {
		name, _ := host["host"].(string)
		if name == "" {
			return nil, fmt.Errorf("ssh host must define host")
		}
		if childSeen[name] {
			return nil, fmt.Errorf("duplicate ssh host %q", name)
		}
		childSeen[name] = true
		if index, exists := positions[name]; exists {
			if err := merge(result[index], host); err != nil {
				return nil, err
			}
			continue
		}
		positions[name] = len(result)
		result = append(result, cloneMap(host))
	}
	return result, nil
}

func packageRepresentationConflict(key string, existing, value any) bool {
	if key != "formulae" && key != "casks" && key != "extensions" {
		return false
	}
	_, existingList := stringsOf(existing)
	_, valueList := stringsOf(value)
	_, existingTable := existing.(map[string]any)
	_, valueTable := value.(map[string]any)
	return (existingList && valueTable) || (existingTable && valueList)
}

func validateRaw(raw map[string]any) error {
	if err := rejectUnknown(raw, "", "version", "profiles", "profile", "homebrew", "mise", "git", "github", "ssh", "vscode", "macos", "shell"); err != nil {
		return err
	}
	if _, err := stringList(raw["profiles"], "profiles"); err != nil {
		return err
	}
	if profile, err := optionalTable(raw, "profile"); err != nil {
		return err
	} else if profile != nil {
		if err := rejectUnknown(profile, "profile", "name", "extends"); err != nil {
			return err
		}
		if _, err := stringList(profile["extends"], "profile.extends"); err != nil {
			return err
		}
	}
	if homebrew, err := optionalTable(raw, "homebrew"); err != nil {
		return err
	} else if homebrew != nil {
		if err := rejectUnknown(homebrew, "homebrew", "formulae", "casks"); err != nil {
			return err
		}
		if err := validatePackageDeclaration(homebrew, "formulae", "homebrew.formulae"); err != nil {
			return err
		}
		if err := validatePackageDeclaration(homebrew, "casks", "homebrew.casks"); err != nil {
			return err
		}
	}
	if mise, err := optionalTable(raw, "mise"); err != nil {
		return err
	} else if mise != nil {
		if err := rejectUnknown(mise, "mise", "tools"); err != nil {
			return err
		}
	}
	if git, err := optionalTable(raw, "git"); err != nil {
		return err
	} else if git != nil {
		if err := rejectUnknown(git, "git", "default_branch", "autocrlf", "pull_rebase", "user_name", "user_email", "fetch_prune", "excludes_file"); err != nil {
			return err
		}
	}
	if github, err := optionalTable(raw, "github"); err != nil {
		return err
	} else if github != nil {
		if err := rejectUnknown(github, "github", "cli", "required"); err != nil {
			return err
		}
	}
	if ssh, err := optionalTable(raw, "ssh"); err != nil {
		return err
	} else if ssh != nil {
		if err := rejectUnknown(ssh, "ssh", "hosts"); err != nil {
			return err
		}
		hosts, _ := sshHostTables(ssh["hosts"])
		for index, host := range hosts {
			if err := rejectUnknown(host, fmt.Sprintf("ssh.hosts[%d]", index), "host", "hostname", "user", "port", "identity_file", "identities_only", "add_keys_to_agent", "use_keychain"); err != nil {
				return err
			}
		}
		if err := validateSSHHostTables(ssh["hosts"]); err != nil {
			return err
		}
	}
	if vscode, err := optionalTable(raw, "vscode"); err != nil {
		return err
	} else if vscode != nil {
		if err := rejectUnknown(vscode, "vscode", "install", "extensions"); err != nil {
			return err
		}
		if err := validatePackageDeclaration(vscode, "extensions", "vscode.extensions"); err != nil {
			return err
		}
	}
	if macos, err := optionalTable(raw, "macos"); err != nil {
		return err
	} else if macos != nil {
		if err := rejectUnknown(macos, "macos", "finder_show_all_files", "show_hidden_files", "dock_autohide", "screenshot_location", "key_repeat", "trackpad_tap_to_click"); err != nil {
			return err
		}
	}
	if shell, err := optionalTable(raw, "shell"); err != nil {
		return err
	} else if shell != nil {
		if err := rejectUnknown(shell, "shell", "zsh"); err != nil {
			return err
		}
		if zsh, err := optionalTable(shell, "zsh"); err != nil {
			return err
		} else if zsh != nil {
			if err := rejectUnknown(zsh, "shell.zsh", "path", "integrations"); err != nil {
				return err
			}
			path, err := stringList(zsh["path"], "shell.zsh.path")
			if err != nil {
				return err
			}
			if hasDuplicate(path) {
				return errors.New("duplicate resource in shell.zsh.path")
			}
			integrations, err := stringList(zsh["integrations"], "shell.zsh.integrations")
			if err != nil {
				return err
			}
			if hasDuplicate(integrations) {
				return errors.New("duplicate resource in shell.zsh.integrations")
			}
		}
	}
	return nil
}

func normalizePackageRepresentations(raw map[string]any) error {
	for _, declaration := range []struct {
		container string
		key       string
		label     string
	}{
		{container: "homebrew", key: "formulae", label: "homebrew.formulae"},
		{container: "homebrew", key: "casks", label: "homebrew.casks"},
		{container: "vscode", key: "extensions", label: "vscode.extensions"},
	} {
		container, ok := raw[declaration.container].(map[string]any)
		if !ok {
			continue
		}
		value, ok := container[declaration.key]
		if !ok {
			continue
		}
		packages, canonical, err := packageList(value, declaration.label)
		if err != nil {
			return err
		}
		if canonical {
			container[declaration.key] = packages
		}
	}
	return nil
}

// normalizeMacOSAliases keeps the public v0.1 spelling for hidden Finder
// files while retaining the established internal/provider-facing field name.
func normalizeMacOSAliases(raw map[string]any) error {
	macos, ok := raw["macos"].(map[string]any)
	if !ok {
		return nil
	}
	const alias, canonical = "show_hidden_files", "finder_show_all_files"
	value, aliased := macos[alias]
	if !aliased {
		return nil
	}
	if _, exists := macos[canonical]; exists {
		return fmt.Errorf("ambiguous macOS setting: use only one of %s or %s", alias, canonical)
	}
	macos[canonical] = value
	delete(macos, alias)
	return nil
}

func validatePackageDeclaration(container map[string]any, key, label string) error {
	value, ok := container[key]
	if !ok {
		return nil
	}
	_, _, err := packageList(value, label)
	return err
}

func packageList(value any, label string) ([]string, bool, error) {
	if packages, ok := stringsOf(value); ok {
		return packages, false, nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("configuration field %s must be a package list", label)
	}
	if err := rejectUnknown(table, label, "packages"); err != nil {
		return nil, false, err
	}
	packages, err := stringList(table["packages"], label+".packages")
	if err != nil {
		return nil, false, err
	}
	return packages, true, nil
}

func optionalTable(raw map[string]any, key string) (map[string]any, error) {
	value, ok := raw[key]
	if !ok {
		return nil, nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("configuration field %s must be a table", key)
	}
	return table, nil
}

func stringList(value any, label string) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	values, ok := stringsOf(value)
	if !ok {
		return nil, fmt.Errorf("configuration field %s must be a string list", label)
	}
	return values, nil
}

func rejectUnknown(table map[string]any, prefix string, allowed ...string) error {
	known := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		known[key] = true
	}
	unknown := make([]string, 0)
	for key := range table {
		if !known[key] {
			if prefix == "" {
				unknown = append(unknown, key)
			} else {
				unknown = append(unknown, prefix+"."+key)
			}
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("unknown configuration field(s): %s", strings.Join(unknown, ", "))
}
func stringsOf(value any) ([]string, bool) {
	values, ok := value.([]any)
	if !ok {
		values2, ok2 := value.([]string)
		return values2, ok2
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		s, ok := value.(string)
		if !ok {
			return nil, false
		}
		result = append(result, s)
	}
	return result, true
}
func unique(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
func joinKeys(keys []toml.Key) string {
	result := make([]string, len(keys))
	for i, key := range keys {
		result[i] = key.String()
	}
	sort.Strings(result)
	return strings.Join(result, ", ")
}
func validate(cfg *Config) error {
	for label, values := range map[string][]string{"homebrew.formulae": cfg.Homebrew.Formulae, "homebrew.casks": cfg.Homebrew.Casks, "vscode.extensions": cfg.VSCode.Extensions} {
		if hasDuplicate(values) {
			return fmt.Errorf("duplicate resource in %s", label)
		}
	}
	if hasDuplicate(mapKeys(cfg.Mise.Tools)) {
		return errors.New("duplicate mise tool")
	}
	if err := validateGit(cfg.Git); err != nil {
		return err
	}
	if err := validateSSH(cfg.SSH); err != nil {
		return err
	}
	if err := validateZsh(cfg.Shell.Zsh); err != nil {
		return err
	}
	return nil
}

func validateZsh(zsh Zsh) error {
	if hasDuplicate(zsh.Path) {
		return errors.New("duplicate resource in shell.zsh.path")
	}
	if hasDuplicate(zsh.Integrations) {
		return errors.New("duplicate resource in shell.zsh.integrations")
	}
	for _, entry := range zsh.Path {
		if strings.TrimSpace(entry) == "" || containsControl(entry) || strings.ContainsAny(entry, " \t;|&<>()`'\\\"") || (!strings.HasPrefix(entry, "/") && !strings.HasPrefix(entry, "$HOME/")) {
			return fmt.Errorf("shell.zsh.path entry %q must be an absolute path or start with $HOME/ without shell syntax", entry)
		}
	}
	for _, integration := range zsh.Integrations {
		switch integration {
		case "mise", "fzf", "direnv", "zoxide", "completion":
		default:
			return fmt.Errorf("unsupported shell.zsh integration %q", integration)
		}
	}
	return nil
}

func validateGit(git Git) error {
	for label, value := range map[string]*string{"git.user_name": git.UserName, "git.user_email": git.UserEmail, "git.excludes_file": git.ExcludesFile} {
		if value != nil && (strings.TrimSpace(*value) == "" || containsControl(*value)) {
			return fmt.Errorf("configuration field %s must be a non-empty single-line value", label)
		}
	}
	return nil
}

func validateSSH(ssh SSH) error {
	seen := map[string]bool{}
	for _, host := range ssh.Hosts {
		if host.Host == "" || containsControl(host.Host) || strings.ContainsAny(host.Host, " \t") {
			return fmt.Errorf("ssh host must be a non-empty single selector")
		}
		if host.Host != "*" && strings.ContainsAny(host.Host, "?!*") {
			return fmt.Errorf("ssh host %q is unsupported: only literal hosts and * are allowed", host.Host)
		}
		if seen[host.Host] {
			return fmt.Errorf("duplicate ssh host %q", host.Host)
		}
		seen[host.Host] = true
		if host.Port != nil && (*host.Port < 1 || *host.Port > 65535) {
			return fmt.Errorf("ssh host %q port must be between 1 and 65535", host.Host)
		}
		for _, value := range []*string{host.Hostname, host.User, host.IdentityFile} {
			if value != nil && (strings.TrimSpace(*value) == "" || containsControl(*value) || strings.ContainsAny(*value, " \t")) {
				return fmt.Errorf("ssh host %q contains an invalid value", host.Host)
			}
		}
	}
	return nil
}

func containsControl(value string) bool {
	return strings.ContainsAny(value, "\x00\r\n")
}
func hasDuplicate(values []string) bool {
	seen := map[string]bool{}
	for _, v := range values {
		if v == "" {
			return true
		}
		if seen[v] {
			return true
		}
		seen[v] = true
	}
	return false
}
func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

type Template struct{ Name, Description, TOML string }

func Templates() []Template {
	return []Template{
		{"Minimal", "Git and Homebrew basics", "version = 1\n[homebrew.formulae]\npackages = [\"git\"]\n"},
		{"Backend", "Backend workstation", "version = 1\n[homebrew.formulae]\npackages = [\"git\", \"curl\", \"jq\"]\n"},
		{"Go", "Go workstation", "version = 1\n[mise.tools]\ngo = \"1.26\"\n"},
		{"Rust", "Rust workstation", "version = 1\n[mise.tools]\nrust = \"stable\"\n"},
		{"Frontend", "Frontend workstation", "version = 1\n[mise.tools]\nnode = \"stable\"\n"},
		{"Platform", "Platform workstation", "version = 1\n[homebrew.formulae]\npackages = [\"terraform\"]\n"},
		{"AI", "AI workstation", "version = 1\n[homebrew.formulae]\npackages = [\"ollama\"]\n"},
		{"Custom", "Empty configuration", "version = 1\n"},
	}
}
