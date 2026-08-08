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
	Homebrew Homebrew `toml:"homebrew"`
	Mise     Mise     `toml:"mise"`
	Git      Git      `toml:"git"`
	GitHub   GitHub   `toml:"github"`
	VSCode   VSCode   `toml:"vscode"`
	MacOS    MacOS    `toml:"macos"`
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
}
type GitHub struct {
	Required *bool `toml:"required"`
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

// Discover finds configuration in command-line, project, XDG, then macOS user locations.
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
	for _, candidate := range []string{filepath.Join(cwd, "devstrap.toml"), filepath.Join(xdg, "devstrap", "config.toml"), filepath.Join(home, "Library", "Application Support", "devstrap", "config.toml")} {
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
	resolved, err := resolve(path, root, nil, map[string]bool{})
	if err != nil {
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

func resolve(configPath string, raw map[string]any, stack []string, visiting map[string]bool) (map[string]any, error) {
	result := map[string]any{}
	profiles, _ := stringsOf(raw["profiles"])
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
		child, err := resolve(configPath, profile, append(stack, name), visiting)
		if err != nil {
			return nil, err
		}
		merge(result, child)
		delete(visiting, name)
	}
	current := cloneMap(raw)
	delete(current, "profiles")
	merge(result, current)
	return result, nil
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
func merge(dst, src map[string]any) {
	for k, value := range src {
		if sourceMap, ok := value.(map[string]any); ok {
			target, ok := dst[k].(map[string]any)
			if !ok {
				target = map[string]any{}
				dst[k] = target
			}
			merge(target, sourceMap)
			continue
		}
		if values, ok := stringsOf(value); ok {
			existing, _ := stringsOf(dst[k])
			dst[k] = unique(append(existing, values...))
			continue
		}
		dst[k] = value
	}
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
	return nil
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
		{"Minimal", "Git and Homebrew basics", "version = 1\n[homebrew]\nformulae = [\\\"git\\\"]\n"},
		{"Backend", "Backend workstation", "version = 1\n[homebrew]\nformulae = [\\\"git\\\", \\\"curl\\\", \\\"jq\\\"]\n"},
		{"Go", "Go workstation", "version = 1\n[mise.tools]\ngo = \\\"1.26\\\"\n"},
		{"Rust", "Rust workstation", "version = 1\n[mise.tools]\nrust = \\\"stable\\\"\n"},
		{"Frontend", "Frontend workstation", "version = 1\n[mise.tools]\nnode = \\\"stable\\\"\n"},
		{"Platform", "Platform workstation", "version = 1\n[homebrew]\nformulae = [\\\"terraform\\\"]\n"},
		{"AI", "AI workstation", "version = 1\n[homebrew]\nformulae = [\\\"ollama\\\"]\n"},
		{"Custom", "Empty configuration", "version = 1\n"},
	}
}
