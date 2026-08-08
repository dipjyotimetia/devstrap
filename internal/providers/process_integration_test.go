package providers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

func TestSystemRunnerReconcilesHomebrewAgainstFakeExecutable(t *testing.T) {
	installFakeExecutables(t)
	formulae := filepath.Join(t.TempDir(), "formulae")
	if err := os.WriteFile(formulae, []byte("git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVSTRAP_FAKE_BREW_FORMULAE", formulae)

	provider := NewHomebrew(config.Config{Homebrew: config.Homebrew{Formulae: []string{"git", "jq"}}}, execx.SystemRunner{})
	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("Detect() actual=%+v diagnostics=%+v err=%v", actual, diagnostics, err)
	}
	changes, _, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || changes[0].Action != core.ActionNoop || changes[1].Action != core.ActionCreate {
		t.Fatalf("Plan() changes=%+v", changes)
	}
	if err := provider.Apply(context.Background(), changes[1]); err != nil {
		t.Fatal(err)
	}
	if err := provider.Verify(context.Background(), changes[1]); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(formulae)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "jq\n") {
		t.Fatalf("fake state did not record install: %q", contents)
	}
}

func TestSystemRunnerUsesAllProviderPrerequisiteExecutables(t *testing.T) {
	logPath := installFakeExecutables(t)
	runner := execx.SystemRunner{}
	cfg := config.Config{}
	for _, provider := range []interface {
		Availability(context.Context) core.Diagnostic
	}{
		NewHomebrew(cfg, runner), NewMise(cfg, runner), NewGit(cfg, runner), NewGitHub(cfg, runner), NewVSCode(cfg, runner), NewMacOS(cfg, runner),
	} {
		if diagnostic := provider.Availability(context.Background()); diagnostic.Message != "" {
			t.Fatalf("unexpected availability diagnostic: %+v", diagnostic)
		}
	}
	contents, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"brew", "mise", "git", "gh", "code", "defaults"} {
		if !strings.Contains(string(contents), name+" ") {
			t.Fatalf("fake %s was not invoked: %s", name, contents)
		}
	}
}

func installFakeExecutables(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
printf '%s %s\n' "$(basename "$0")" "$*" >> "$DEVSTRAP_FAKE_LOG"
case "$(basename "$0"):$1" in
  brew:--version) echo 'Homebrew 4.0';;
  brew:list) if [ "$2" = '--formula' ]; then cat "$DEVSTRAP_FAKE_BREW_FORMULAE"; fi;;
  brew:install) if [ "$2" = '--cask' ]; then printf '%s\n' "$3" >> "$DEVSTRAP_FAKE_BREW_CASKS"; else printf '%s\n' "$2" >> "$DEVSTRAP_FAKE_BREW_FORMULAE"; fi;;
  mise:--version) echo 'mise 2026.1.0';;
  git:--version) echo 'git version 2.50.0';;
  gh:auth) exit 0;;
  code:--version) echo '1.0.0';;
  defaults:help) exit 0;;
  killall:*) exit 0;;
esac
`
	for _, name := range []string{"brew", "mise", "git", "gh", "code", "defaults", "killall"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DEVSTRAP_FAKE_LOG", logPath)
	t.Setenv("DEVSTRAP_FAKE_BREW_CASKS", filepath.Join(dir, "casks"))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}
