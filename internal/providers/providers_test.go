package providers

import (
	"context"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

func TestHomebrewPlansOnlyMissingDeclaredPackages(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		if strings.Join(command.Args, " ") == "list --formula --full-name" {
			return execx.Result{Stdout: "git\nunmanaged\n"}, nil
		}
		if strings.Join(command.Args, " ") == "list --cask --full-name" {
			return execx.Result{Stdout: "firefox\n"}, nil
		}
		return execx.Result{}, nil
	}}
	provider := NewHomebrew(config.Config{Homebrew: config.Homebrew{Formulae: []string{"git", "jq"}, Casks: []string{"firefox", "visual-studio-code"}}}, runner)
	actual, _, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	changes, _, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 4 || changes[0].Action != "noop" || changes[1].Resource.Name != "jq" || changes[1].Action != "create" {
		t.Fatalf("changes=%+v", changes)
	}
}

func TestMacOSWritesTypedDefaultsAndRestartsAffectedApplication(t *testing.T) {
	value := true
	runner := &execx.FakeRunner{}
	provider := NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &value}}, runner)
	if err := provider.Apply(context.Background(), provider.change("finder_show_all_files", "false", "true")); err != nil {
		t.Fatal(err)
	}
	if len(runner.Commands) != 2 {
		t.Fatalf("commands=%+v", runner.Commands)
	}
	if got := strings.Join(runner.Commands[0].Args, " "); got != "write com.apple.finder AppleShowAllFiles -bool true" {
		t.Fatalf("defaults args=%q", got)
	}
	if got := strings.Join(runner.Commands[1].Args, " "); got != "Finder" {
		t.Fatalf("killall args=%q", got)
	}
}
