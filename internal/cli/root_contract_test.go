package cli

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/engine"
)

func TestTargetRestrictsPlanningAndApplyingToOneProvider(t *testing.T) {
	setTestDarwin(t)
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	alpha, beta := &namedCLIProvider{name: "alpha"}, &namedCLIProvider{name: "beta"}
	var stdout, stderr bytes.Buffer
	root := newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
		return []engine.Provider{alpha, beta}, map[string]engine.Provider{"alpha": alpha, "beta": beta}
	}})
	root.SetArgs([]string{"--config", configPath, "plan", "--target", "alpha", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if alpha.detected != 1 || beta.detected != 0 || !strings.Contains(stdout.String(), `"Provider": "alpha"`) || strings.Contains(stdout.String(), `"Provider": "beta"`) {
		t.Fatalf("target plan detected alpha=%d beta=%d output=%q", alpha.detected, beta.detected, stdout.String())
	}

	stdout.Reset()
	root = newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
		return []engine.Provider{alpha, beta}, map[string]engine.Provider{"alpha": alpha, "beta": beta}
	}})
	root.SetArgs([]string{"--config", configPath, "apply", "--target", "beta", "--yes"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if alpha.applied != 0 || beta.applied != 1 {
		t.Fatalf("target apply alpha=%d beta=%d", alpha.applied, beta.applied)
	}

	stdout.Reset()
	root = newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
		return []engine.Provider{alpha, beta}, map[string]engine.Provider{"alpha": alpha, "beta": beta}
	}})
	root.SetArgs([]string{"--config", configPath, "status", "--target", "beta"})
	if err := root.Execute(); err != nil || !strings.Contains(stdout.String(), "beta") || !strings.Contains(stdout.String(), "drift") {
		t.Fatalf("target status output=%q err=%v", stdout.String(), err)
	}

	stdout.Reset()
	root = newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
		return []engine.Provider{alpha, beta}, map[string]engine.Provider{"alpha": alpha, "beta": beta}
	}})
	root.SetArgs([]string{"--config", configPath, "diff", "--target", "alpha"})
	err := root.Execute()
	if ExitCode(err) != int(core.ExitChanges) || !strings.Contains(stdout.String(), "alpha.resource.sample") {
		t.Fatalf("target diff output=%q err=%v", stdout.String(), err)
	}

	root = newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
		return []engine.Provider{alpha, beta}, map[string]engine.Provider{"alpha": alpha, "beta": beta}
	}})
	root.SetArgs([]string{"--config", configPath, "doctor", "--target", "beta"})
	if err := root.Execute(); err != nil || alpha.detected != 2 || beta.detected != 3 {
		t.Fatalf("target doctor alpha=%d beta=%d err=%v", alpha.detected, beta.detected, err)
	}
}

func TestQuietSuppressesHumanPlanOutputButNotJSON(t *testing.T) {
	setTestDarwin(t)
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		provider := &namedCLIProvider{name: "alpha"}
		root := newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
			return []engine.Provider{provider}, map[string]engine.Provider{"alpha": provider}
		}})
		root.SetArgs(append([]string{"--config", configPath}, args...))
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		return stdout.String()
	}
	if got := run("--quiet", "plan"); got != "" {
		t.Fatalf("quiet text output = %q, want empty", got)
	}
	if got := run("--quiet", "--json", "plan"); !strings.Contains(got, `"schema_version": 1`) {
		t.Fatalf("quiet JSON output = %q", got)
	}
}

func TestInitNonInteractiveRequiresSelectionAndForceControlsOverwrite(t *testing.T) {
	setTestDarwin(t)
	destination := filepath.Join(t.TempDir(), "devstrap.toml")
	run := func(args ...string) error {
		root := NewRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{})
		root.SetArgs(args)
		return root.Execute()
	}
	if err := run("init", "--non-interactive", "--output", destination); ExitCode(err) != int(core.ExitInvalid) {
		t.Fatalf("missing selection error = %v, exit=%d", err, ExitCode(err))
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("init created %q without explicit selection: %v", destination, err)
	}
	if err := run("init", "--non-interactive", "--profile", "Go", "--output", destination); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(original), `go = "1.26"`) {
		t.Fatalf("init profile output = %q", original)
	}
	if err := run("init", "--non-interactive", "--profile", "Custom", "--output", destination); ExitCode(err) != int(core.ExitInvalid) {
		t.Fatalf("overwrite without --force error = %v, exit=%d", err, ExitCode(err))
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != string(original) {
		t.Fatalf("overwrite without force changed config: %q, %v", got, err)
	}
	if err := run("init", "--non-interactive", "--profile", "Custom", "--force", "--output", destination); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != "version = 1\n" {
		t.Fatalf("forced overwrite = %q, %v", got, err)
	}
}

func TestProfilesListsStarterProfiles(t *testing.T) {
	var stdout, stderr bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &stdout, &stderr)
	root.SetArgs([]string{"profiles"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); !strings.Contains(got, "Minimal") || !strings.Contains(got, "Go") || !strings.Contains(got, "Custom") {
		t.Fatalf("profiles output = %q", got)
	}
}

func TestProvidersListsZsh(t *testing.T) {
	setTestDarwin(t)
	var stdout, stderr bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &stdout, &stderr)
	root.SetArgs([]string{"providers"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "zsh\n") {
		t.Fatalf("providers output = %q", stdout.String())
	}
}

func TestStateCommandsRejectGlobalProfileSelectionUntilConfigPrecedenceExists(t *testing.T) {
	setTestDarwin(t)
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--config", configPath, "plan", "--profile", "base"},
		{"export", "--profile", "base"},
	} {
		root := NewRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{})
		root.SetArgs(args)
		err := root.Execute()
		if ExitCode(err) != int(core.ExitInvalid) || !strings.Contains(err.Error(), "only with devstrap init") {
			t.Fatalf("args=%q global profile selection error = %v, exit=%d", args, err, ExitCode(err))
		}
	}
}

type namedCLIProvider struct {
	name              string
	detected, applied int
}

func (p *namedCLIProvider) Name() string                                 { return p.name }
func (p *namedCLIProvider) Availability(context.Context) core.Diagnostic { return core.Diagnostic{} }
func (p *namedCLIProvider) Detect(context.Context) ([]core.Resource, []core.Diagnostic, error) {
	p.detected++
	return []core.Resource{{ID: core.ResourceID{Provider: p.name, Type: "resource", Name: "sample"}, State: core.StateAbsent}}, nil, nil
}
func (p *namedCLIProvider) Plan(context.Context, []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	return []core.Change{{Resource: core.ResourceID{Provider: p.name, Type: "resource", Name: "sample"}, Action: core.ActionCreate, After: "configured"}}, nil, nil
}
func (p *namedCLIProvider) Apply(context.Context, core.Change) error { p.applied++; return nil }
func (*namedCLIProvider) Verify(context.Context, core.Change) error  { return nil }
