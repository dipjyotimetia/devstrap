package providers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

func TestZshRequiresAdoptionAndPreservesUnmanagedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	original := []byte("export EDITOR=code\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testZshProvider(path, false)
	change := plannedZshChange(t, provider)
	if change.Action != core.ActionCreate {
		t.Fatalf("change action = %s, want create", change.Action)
	}
	if err := provider.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "--adopt-zsh-config") {
		t.Fatalf("apply without adoption = %v", err)
	}
	assertFileContents(t, path, original)

	provider.AuthorizeAdoption(true)
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, string(original)) || !strings.Contains(text, zshManagedBegin) || !strings.Contains(text, "mise activate zsh") || !strings.Contains(text, zshManagedEnd) {
		t.Fatalf("managed zsh configuration = %q", text)
	}
	if err := provider.Verify(context.Background(), change); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestZshUpdatesOnlyManagedBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	prefix := "export EDITOR=code\n\n"
	oldBlock := zshManagedBegin + "\n# old\n" + zshManagedEnd + "\n"
	suffix := "\nalias gs='git status'\n"
	if err := os.WriteFile(path, []byte(prefix+oldBlock+suffix), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testZshProvider(path, false)
	change := plannedZshChange(t, provider)
	if change.Action != core.ActionUpdate {
		t.Fatalf("change action = %s, want update", change.Action)
	}
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(data); !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, suffix) || !strings.Contains(text, "zoxide init zsh") {
		t.Fatalf("updated zsh configuration = %q", text)
	}
}

func TestZshDryRunAndMalformedMarkersAreSafe(t *testing.T) {
	t.Run("dry run", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".zshrc")
		original := []byte("export EDITOR=code\n")
		if err := os.WriteFile(path, original, 0o600); err != nil {
			t.Fatal(err)
		}
		provider := testZshProvider(path, true)
		change := plannedZshChange(t, provider)
		if err := provider.Apply(context.Background(), change); err != nil {
			t.Fatal(err)
		}
		assertFileContents(t, path, original)
	})
	t.Run("malformed markers", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".zshrc")
		if err := os.WriteFile(path, []byte(zshManagedBegin+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		provider := testZshProvider(path, false)
		actual, _, err := provider.Detect(context.Background())
		if err != nil || len(actual) != 1 || actual[0].State != core.StateError {
			t.Fatalf("Detect() = %#v, %v", actual, err)
		}
	})
}

func TestZshReportsUnavailableDeclaredIntegration(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		if command.Program == "fzf" {
			return execx.Result{}, errors.New("missing fzf")
		}
		return execx.Result{}, nil
	}}
	provider := NewZshAt(testZshConfig(), execx.SystemFiles{}, runner, path)
	_, diagnostics, err := provider.Detect(context.Background())
	if err != nil || len(diagnostics) != 1 || diagnostics[0].Severity != "warning" || !strings.Contains(diagnostics[0].Message, "fzf") {
		t.Fatalf("Detect() diagnostics=%#v err=%v", diagnostics, err)
	}
}

func TestZshDiagnosesUnmanagedRuntimeActivationAndRiskyAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	contents := []byte("eval \"$(fnm env --shell zsh)\"\nalias gca='git commit --amend --no-edit'\n")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testZshProvider(path, false)
	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil || len(actual) != 1 || actual[0].State != core.StateError || actual[0].Value != "runtime-conflict" || len(diagnostics) != 2 {
		t.Fatalf("Detect() actual=%#v diagnostics=%#v err=%v", actual, diagnostics, err)
	}
	if !strings.Contains(diagnostics[0].Message, "fnm") || !strings.Contains(diagnostics[1].Message, "aliases") {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	changes, planDiagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil || len(changes) != 0 || len(planDiagnostics) != 1 || planDiagnostics[0].Severity != "error" || !strings.Contains(planDiagnostics[0].Remediation, "Retire") {
		t.Fatalf("Plan() changes=%#v diagnostics=%#v err=%v", changes, planDiagnostics, err)
	}
}

func TestZshKeepsSDKMANActivationAdvisory(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".zshrc")
	if err := os.WriteFile(path, []byte("source $HOME/.sdkman/bin/sdkman-init.sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testZshProvider(path, false)
	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil || len(actual) != 1 || actual[0].State != core.StateAbsent || len(diagnostics) != 1 || !strings.Contains(diagnostics[0].Message, "SDKMAN") {
		t.Fatalf("Detect() actual=%#v diagnostics=%#v err=%v", actual, diagnostics, err)
	}
	changes, planDiagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil || len(changes) != 1 || changes[0].Action != core.ActionCreate || len(planDiagnostics) != 0 {
		t.Fatalf("Plan() changes=%#v diagnostics=%#v err=%v", changes, planDiagnostics, err)
	}
}

func testZshProvider(path string, dryRun bool) *Zsh {
	return NewZshAt(testZshConfig(), execx.SystemFiles{DryRunMode: dryRun}, &execx.FakeRunner{}, path)
}

func testZshConfig() config.Config {
	return config.Config{Shell: config.Shell{Zsh: config.Zsh{
		Path:         []string{"$HOME/.local/bin", "/opt/homebrew/opt/libpq/bin"},
		Integrations: []string{"mise", "fzf", "direnv", "zoxide", "completion"},
	}}}
}

func plannedZshChange(t *testing.T, provider *Zsh) core.Change {
	t.Helper()
	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("Detect() actual=%#v diagnostics=%#v err=%v", actual, diagnostics, err)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil || len(diagnostics) != 0 || len(changes) != 1 {
		t.Fatalf("Plan() changes=%#v diagnostics=%#v err=%v", changes, diagnostics, err)
	}
	return changes[0]
}
