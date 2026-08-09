package providers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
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

func TestHomebrewDetectReportsUnavailablePrerequisite(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		if command.Program == "brew" && strings.Join(command.Args, " ") == "--version" {
			return execx.Result{}, errors.New("executable file not found")
		}
		t.Fatalf("detect invoked %s after Homebrew was unavailable", command.String())
		return execx.Result{}, nil
	}}
	provider := NewHomebrew(config.Config{Homebrew: config.Homebrew{Formulae: []string{"git"}}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())

	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(actual) != 0 {
		t.Fatalf("Detect() resources = %+v, want none", actual)
	}
	if len(diagnostics) != 1 || diagnostics[0].Remediation != "Install brew, then re-run devstrap." {
		t.Fatalf("Detect() diagnostics = %+v, want actionable Homebrew remediation", diagnostics)
	}
}

func TestProvidersDetectUnavailablePrerequisiteWithoutPlanningChanges(t *testing.T) {
	value := true
	tests := []struct {
		name     string
		provider interface {
			Detect(context.Context) ([]core.Resource, []core.Diagnostic, error)
		}
	}{
		{name: "mise", provider: NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, unavailableRunner())},
		{name: "git", provider: NewGit(config.Config{Git: config.Git{DefaultBranch: stringPointer("main")}}, unavailableRunner())},
		{name: "vscode", provider: NewVSCode(config.Config{VSCode: config.VSCode{Extensions: []string{"golang.Go"}}}, unavailableRunner())},
		{name: "macos", provider: NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &value}}, unavailableRunner())},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, diagnostics, err := test.provider.Detect(context.Background())
			if err != nil {
				t.Fatalf("Detect() error = %v, want actionable availability diagnostic", err)
			}
			if len(actual) != 0 || len(diagnostics) != 1 || diagnostics[0].Severity != "error" || diagnostics[0].Remediation == "" {
				t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want no resources and one actionable error", actual, diagnostics)
			}
		})
	}
}

func TestMiseDetectRejectsRequestedVersionPrefix(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "mise 2026.1.0\n"}, nil
		case "ls --installed --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.26.9"}]}`}, nil
		case "ls --global --json":
			return execx.Result{Stdout: `{"go":[{"requested_version":"1.26.9","version":"1.26.9"}]}`}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())

	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(diagnostics) != 0 || len(actual) != 1 || actual[0].Value != "1.26.9" {
		t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want exact global version mismatch without diagnostics", actual, diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(diagnostics) != 0 || len(changes) != 1 || changes[0].Action != core.ActionUpdate || changes[0].Before != "1.26.9" || changes[0].After != "1.26" {
		t.Fatalf("Plan() = changes=%+v diagnostics=%+v, want update from 1.26.9 to 1.26", changes, diagnostics)
	}
}

func TestMiseConvergesRequestedGlobalSelectorToInstalledResolution(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "mise 2026.1.0\n"}, nil
		case "ls --installed --json":
			return execx.Result{Stdout: `{"node":[{"version":"22.4.0"}]}`}, nil
		case "ls --global --json":
			return execx.Result{Stdout: `{"node":[{"requested_version":"stable","version":"22.4.0"}]}`}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"node": "stable"}}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(diagnostics) != 0 || len(actual) != 1 || actual[0].Value != "stable" {
		t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want reconciled stable selector", actual, diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(diagnostics) != 0 || len(changes) != 1 || changes[0].Action != core.ActionNoop {
		t.Fatalf("Plan() = changes=%+v diagnostics=%+v, want stable no-op", changes, diagnostics)
	}
	if err := provider.Verify(context.Background(), core.Change{Resource: actual[0].ID, After: "stable"}); err != nil {
		t.Fatalf("Verify() error = %v, want requested selector verification success", err)
	}
}

func TestMiseConvergesRequestedNumericSelectorToInstalledResolution(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "mise 2026.1.0\n"}, nil
		case "ls --installed --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.26.9"}]}`}, nil
		case "ls --global --json":
			return execx.Result{Stdout: `{"go":[{"requested_version":"1.26","version":"1.26.9"}]}`}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(diagnostics) != 0 || len(actual) != 1 || actual[0].Value != "1.26" {
		t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want reconciled 1.26 selector", actual, diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(diagnostics) != 0 || len(changes) != 1 || changes[0].Action != core.ActionNoop {
		t.Fatalf("Plan() = changes=%+v diagnostics=%+v, want 1.26 no-op", changes, diagnostics)
	}
}

func TestProviderApplyMarksConfigDerivedArgumentsSensitive(t *testing.T) {
	value := "/private/screenshot-location"
	branch := "trunk"
	tests := []struct {
		name      string
		apply     func(*execx.FakeRunner) error
		secret    string
		positions map[int][]int
	}{
		{
			name: "homebrew cask",
			apply: func(runner *execx.FakeRunner) error {
				return NewHomebrew(config.Config{}, runner).Apply(context.Background(), core.Change{Resource: core.ResourceID{Provider: "homebrew", Type: "cask", Name: "private.cask"}})
			},
			secret:    "private.cask",
			positions: map[int][]int{0: {2}},
		},
		{
			name: "mise selector",
			apply: func(runner *execx.FakeRunner) error {
				return NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"node": "stable"}}}, runner).Apply(context.Background(), core.Change{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "node"}})
			},
			secret:    "node@stable",
			positions: map[int][]int{0: {1}, 1: {2}},
		},
		{
			name: "git setting",
			apply: func(runner *execx.FakeRunner) error {
				return NewGit(config.Config{Git: config.Git{DefaultBranch: &branch}}, runner).Apply(context.Background(), core.Change{Resource: core.ResourceID{Provider: "git", Type: "setting", Name: "init.defaultBranch"}})
			},
			secret:    "trunk",
			positions: map[int][]int{0: {2, 3}},
		},
		{
			name: "vscode extension",
			apply: func(runner *execx.FakeRunner) error {
				return NewVSCode(config.Config{VSCode: config.VSCode{Extensions: []string{"private.extension"}}}, runner).Apply(context.Background(), core.Change{Resource: core.ResourceID{Provider: "vscode", Type: "extension", Name: "private.extension"}})
			},
			secret:    "private.extension",
			positions: map[int][]int{0: {1}},
		},
		{
			name: "macos value",
			apply: func(runner *execx.FakeRunner) error {
				return NewMacOS(config.Config{MacOS: config.MacOS{ScreenshotLocation: &value}}, runner).Apply(context.Background(), core.Change{Resource: core.ResourceID{Provider: "macos", Type: "setting", Name: "screenshot_location"}})
			},
			secret:    value,
			positions: map[int][]int{0: {4}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &execx.FakeRunner{}
			if err := test.apply(runner); err != nil {
				t.Fatalf("Apply() error = %v", err)
			}
			for commandIndex, positions := range test.positions {
				if len(runner.Commands) <= commandIndex {
					t.Fatalf("commands = %+v, want command %d", runner.Commands, commandIndex)
				}
				for _, position := range positions {
					if !runner.Commands[commandIndex].SensitiveArgs[position] {
						t.Fatalf("command %s did not redact argument %d", runner.Commands[commandIndex].String(), position)
					}
				}
			}
			for _, command := range runner.Commands {
				if rendered := command.String(); strings.Contains(rendered, test.secret) {
					t.Fatalf("rendered command leaks config-derived value %q: %s", test.secret, rendered)
				}
			}
		})
	}
}

func TestGitVerifyRejectsMismatchedPresentSetting(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "git version 2.50.0\n"}, nil
		case "config --global --get init.defaultBranch":
			return execx.Result{Stdout: "trunk\n"}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewGit(config.Config{Git: config.Git{DefaultBranch: stringPointer("main")}}, runner)

	err := provider.Verify(context.Background(), core.Change{Resource: core.ResourceID{Provider: "git", Type: "setting", Name: "init.defaultBranch"}, After: "main"})

	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("Verify() error = %v, want value mismatch failure", err)
	}
}

func TestGitPlansExpandedSettingsAndMarksPrivateValuesSensitive(t *testing.T) {
	name, email, excludes := "Example Developer", "example@example.test", "~/.config/git/ignore"
	prune := true
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "git version 2.50.0\n"}, nil
		case "config --global --get user.name":
			return execx.Result{Stdout: name + "\n"}, nil
		case "config --global --get user.email":
			return execx.Result{Stdout: "old@example.test\n"}, nil
		case "config --global --get core.excludesFile":
			return execx.Result{ExitCode: 1}, errors.New("unset")
		case "config --global --get fetch.prune":
			return execx.Result{Stdout: "true\n"}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewGit(config.Config{Git: config.Git{UserName: &name, UserEmail: &email, ExcludesFile: &excludes, FetchPrune: &prune}}, runner)
	actual, _, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	changes, _, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]core.Change{}
	for _, change := range changes {
		byName[change.Resource.Name] = change
	}
	if !byName["user.name"].Sensitive || !byName["user.email"].Sensitive || !byName["core.excludesFile"].Sensitive {
		t.Fatalf("private changes were not marked sensitive: %#v", changes)
	}
	if byName["fetch.prune"].Sensitive || byName["fetch.prune"].Action != core.ActionNoop {
		t.Fatalf("fetch.prune change = %#v", byName["fetch.prune"])
	}
}

func TestMacOSVerifyRejectsMismatchedPresentSetting(t *testing.T) {
	value := true
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "help":
			return execx.Result{}, nil
		case "read com.apple.finder AppleShowAllFiles":
			return execx.Result{Stdout: "0\n"}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &value}}, runner)

	err := provider.Verify(context.Background(), core.Change{Resource: core.ResourceID{Provider: "macos", Type: "setting", Name: "finder_show_all_files"}, After: "true"})

	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("Verify() error = %v, want value mismatch failure", err)
	}
}

func TestMiseVerifyRejectsMismatchedGlobalSelection(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "mise 2026.1.0\n"}, nil
		case "ls --installed --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.26"}]}`}, nil
		case "ls --global --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.25"}]}`}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, runner)

	err := provider.Verify(context.Background(), core.Change{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "go"}, After: "1.26"})

	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("Verify() error = %v, want global selection mismatch failure", err)
	}
}

func TestMiseVerifyRejectsMissingInstalledGlobalVersion(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "mise 2026.1.0\n"}, nil
		case "ls --installed --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.25"}]}`}, nil
		case "ls --global --json":
			return execx.Result{Stdout: `{"go":[{"version":"1.26"}]}`}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, runner)

	err := provider.Verify(context.Background(), core.Change{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "go"}, After: "1.26"})

	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("Verify() error = %v, want installed version mismatch failure", err)
	}
}

func TestGitPlansMismatchedSettingAsUpdate(t *testing.T) {
	want := "main"
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "git version 2.50.0\n"}, nil
		case "config --global --get init.defaultBranch":
			return execx.Result{Stdout: "trunk\n"}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewGit(config.Config{Git: config.Git{DefaultBranch: &want}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("Detect() diagnostics = %+v, want none", diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(diagnostics) != 0 || len(changes) != 1 || changes[0].Action != core.ActionUpdate || changes[0].Before != "trunk" || changes[0].After != "main" {
		t.Fatalf("Plan() = changes=%+v diagnostics=%+v, want update trunk -> main", changes, diagnostics)
	}
}

func TestMacOSPlansExistingDifferentSettingAsUpdate(t *testing.T) {
	want := true
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "help":
			return execx.Result{}, nil
		case "read com.apple.finder AppleShowAllFiles":
			return execx.Result{Stdout: "0\n"}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &want}}, runner)

	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("Detect() diagnostics = %+v, want none", diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(diagnostics) != 0 || len(changes) != 1 || changes[0].Action != core.ActionUpdate || changes[0].Before != "false" || changes[0].After != "true" {
		t.Fatalf("Plan() = changes=%+v diagnostics=%+v, want update false -> true", changes, diagnostics)
	}
}

func TestVSCodeVerificationFailsWhenExtensionRemainsMissing(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch strings.Join(command.Args, " ") {
		case "--version":
			return execx.Result{Stdout: "1.100.0\n"}, nil
		case "--list-extensions":
			return execx.Result{}, nil
		default:
			t.Fatalf("unexpected command: %s", command.String())
			return execx.Result{}, nil
		}
	}}
	provider := NewVSCode(config.Config{VSCode: config.VSCode{Extensions: []string{"golang.Go"}}}, runner)

	err := provider.Verify(context.Background(), core.Change{Resource: core.ResourceID{Provider: "vscode", Type: "extension", Name: "golang.Go"}})

	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("Verify() error = %v, want verification failure", err)
	}
}

func TestGitHubDoctorRemainsNonInteractive(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		if command.Program != "gh" || strings.Join(command.Args, " ") != "auth status" {
			t.Fatalf("unexpected command: %s", command.String())
		}
		return execx.Result{ExitCode: 1}, errors.New("not logged in")
	}}
	provider := NewGitHub(config.Config{}, runner)

	diagnostic := provider.Availability(context.Background())

	if diagnostic.Severity != "warning" || !strings.Contains(diagnostic.Remediation, "gh auth login yourself") {
		t.Fatalf("Availability() = %+v, want an actionable non-interactive warning", diagnostic)
	}
}

func TestProviderDetectPropagatesUnexpectedCommandFailure(t *testing.T) {
	value := true
	tests := []struct {
		name     string
		provider interface {
			Detect(context.Context) ([]core.Resource, []core.Diagnostic, error)
		}
	}{
		{name: "homebrew", provider: NewHomebrew(config.Config{Homebrew: config.Homebrew{Formulae: []string{"git"}}}, commandFailureRunner())},
		{name: "mise", provider: NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, commandFailureRunner())},
		{name: "git", provider: NewGit(config.Config{Git: config.Git{DefaultBranch: stringPointer("main")}}, commandFailureRunner())},
		{name: "vscode", provider: NewVSCode(config.Config{VSCode: config.VSCode{Extensions: []string{"golang.Go"}}}, commandFailureRunner())},
		{name: "macos", provider: NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &value}}, commandFailureRunner())},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, diagnostics, err := test.provider.Detect(context.Background())
			if err == nil {
				t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want command failure", actual, diagnostics)
			}
			if len(actual) != 0 || len(diagnostics) != 0 {
				t.Fatalf("Detect() = resources=%+v diagnostics=%+v, want no inferred state", actual, diagnostics)
			}
		})
	}
}

func TestProviderAppliesAreSafeWithDryRunRunner(t *testing.T) {
	value := true
	branch := "main"
	tests := []struct {
		name     string
		provider interface {
			Apply(context.Context, core.Change) error
		}
		change core.Change
	}{
		{
			name:     "homebrew",
			provider: NewHomebrew(config.Config{}, execx.SystemRunner{DryRun: true}),
			change:   core.Change{Resource: core.ResourceID{Provider: "homebrew", Type: "formula", Name: "definitely-not-installed"}},
		},
		{
			name:     "mise",
			provider: NewMise(config.Config{Mise: config.Mise{Tools: map[string]string{"go": "1.26"}}}, execx.SystemRunner{DryRun: true}),
			change:   core.Change{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "go"}},
		},
		{
			name:     "git",
			provider: NewGit(config.Config{Git: config.Git{DefaultBranch: &branch}}, execx.SystemRunner{DryRun: true}),
			change:   core.Change{Resource: core.ResourceID{Provider: "git", Type: "setting", Name: "init.defaultBranch"}},
		},
		{
			name:     "vscode",
			provider: NewVSCode(config.Config{VSCode: config.VSCode{Extensions: []string{"golang.Go"}}}, execx.SystemRunner{DryRun: true}),
			change:   core.Change{Resource: core.ResourceID{Provider: "vscode", Type: "extension", Name: "golang.Go"}},
		},
		{
			name:     "macos",
			provider: NewMacOS(config.Config{MacOS: config.MacOS{FinderShowAllFiles: &value}}, execx.SystemRunner{DryRun: true}),
			change:   core.Change{Resource: core.ResourceID{Provider: "macos", Type: "setting", Name: "finder_show_all_files"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.provider.Apply(context.Background(), test.change); err != nil {
				t.Fatalf("Apply() error = %v, want simulated mutation", err)
			}
		})
	}
}

func unavailableRunner() *execx.FakeRunner {
	return &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		return execx.Result{}, errors.New(command.Program + " unavailable")
	}}
}

func commandFailureRunner() *execx.FakeRunner {
	return &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		if strings.Join(command.Args, " ") == "--version" || strings.Join(command.Args, " ") == "help" {
			return execx.Result{}, nil
		}
		return execx.Result{ExitCode: 2}, errors.New(command.Program + " command failed")
	}}
}

func stringPointer(value string) *string { return &value }
