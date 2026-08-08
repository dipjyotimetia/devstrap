package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

func TestExportTOMLIncludesSupportedSafeStateInStableOrder(t *testing.T) {
	defaultBranch := "main"
	autoCRLF := "input"
	pullRebase := true
	vscodeInstalled := true
	finderShowAllFiles := true
	dockAutohide := false
	keyRepeat := 2
	trackpadTapToClick := true

	got := exportTOML(config.Config{
		Version:  1,
		Homebrew: config.Homebrew{Formulae: []string{"zsh", "git"}, Casks: []string{"firefox", "visual-studio-code"}},
		Mise:     config.Mise{Tools: map[string]string{"node": "22.0.0", "go": "1.26.0"}},
		Git: config.Git{
			DefaultBranch: &defaultBranch,
			AutoCRLF:      &autoCRLF,
			PullRebase:    &pullRebase,
		},
		VSCode: config.VSCode{Install: &vscodeInstalled, Extensions: []string{"zeta.extension", "alpha.extension"}},
		MacOS: config.MacOS{
			FinderShowAllFiles: &finderShowAllFiles,
			DockAutohide:       &dockAutohide,
			ScreenshotLocation: testStringPointer("/tmp/screenshots"),
			KeyRepeat:          &keyRepeat,
			TrackpadTapToClick: &trackpadTapToClick,
		},
	})

	want := strings.Join([]string{
		"version = 1",
		"[homebrew]",
		"formulae = [\"git\", \"zsh\"]",
		"casks = [\"firefox\", \"visual-studio-code\"]",
		"[mise.tools]",
		"go = \"1.26.0\"",
		"node = \"22.0.0\"",
		"[git]",
		"default_branch = \"main\"",
		"autocrlf = \"input\"",
		"pull_rebase = true",
		"[vscode]",
		"install = true",
		"extensions = [\"alpha.extension\", \"zeta.extension\"]",
		"[macos]",
		"finder_show_all_files = true",
		"dock_autohide = false",
		"screenshot_location = \"/tmp/screenshots\"",
		"key_repeat = 2",
		"trackpad_tap_to_click = true",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("exportTOML() =\n%s\nwant:\n%s", got, want)
	}
}

func TestExportTOMLEscapesValuesAndDeduplicatesDetectedLists(t *testing.T) {
	got := exportTOML(config.Config{
		Version:  config.Version,
		Homebrew: config.Homebrew{Formulae: []string{"git", "git", "bell\a"}},
		Mise:     config.Mise{Tools: map[string]string{"unsafe\"tool": "line\nvalue"}},
	})
	for _, want := range []string{
		`formulae = ["bell\u0007", "git"]`,
		`"unsafe\"tool" = "line\nvalue"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("exportTOML() = %q, missing %q", got, want)
		}
	}
	path := filepath.Join(t.TempDir(), "devstrap.generated.toml")
	if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(path); err != nil {
		t.Fatalf("generated TOML is invalid: %v", err)
	}
}

func testStringPointer(value string) *string { return &value }

func TestDetectExportStateReadsOnlySupportedState(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, command execx.Command) (execx.Result, error) {
		switch command.Program + " " + strings.Join(command.Args, " ") {
		case "brew list --formula --full-name":
			return execx.Result{Stdout: "zsh\ngit\n"}, nil
		case "brew list --cask --full-name":
			return execx.Result{Stdout: "firefox\n"}, nil
		case "mise ls --global --json":
			return execx.Result{Stdout: `{"node":[{"version":"22.0.0"}],"go":[{"version":"1.26.0"}],"multi":[{"version":"1"},{"version":"2"}]}`}, nil
		case "git config --global --get init.defaultBranch":
			return execx.Result{Stdout: "main\n"}, nil
		case "git config --global --get core.autocrlf":
			return execx.Result{Stdout: "input\n"}, nil
		case "git config --global --get pull.rebase":
			return execx.Result{Stdout: "true\n"}, nil
		case "code --list-extensions":
			return execx.Result{Stdout: "zeta.extension\nalpha.extension\n"}, nil
		case "defaults read com.apple.finder AppleShowAllFiles":
			return execx.Result{Stdout: "1\n"}, nil
		case "defaults read com.apple.dock autohide":
			return execx.Result{Stdout: "0\n"}, nil
		case "defaults read com.apple.screencapture location":
			return execx.Result{Stdout: "/Users/example/Screenshots\n"}, nil
		case "defaults read NSGlobalDomain KeyRepeat":
			return execx.Result{Stdout: "2\n"}, nil
		case "defaults read com.apple.AppleMultitouchTrackpad Clicking":
			return execx.Result{Stdout: "1\n"}, nil
		default:
			return execx.Result{}, fmt.Errorf("unexpected command: %s %s", command.Program, strings.Join(command.Args, " "))
		}
	}}

	got, err := detectExportState(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != config.Version || strings.Join(got.Homebrew.Formulae, ",") != "git,zsh" || strings.Join(got.Homebrew.Casks, ",") != "firefox" {
		t.Fatalf("homebrew state = %+v", got.Homebrew)
	}
	if want := map[string]string{"go": "1.26.0", "node": "22.0.0"}; !maps.Equal(got.Mise.Tools, want) {
		t.Fatalf("mise tools = %#v, want %#v", got.Mise.Tools, want)
	}
	if got.Git.DefaultBranch == nil || *got.Git.DefaultBranch != "main" || got.Git.AutoCRLF == nil || *got.Git.AutoCRLF != "input" || got.Git.PullRebase == nil || !*got.Git.PullRebase {
		t.Fatalf("git state = %+v", got.Git)
	}
	if got.VSCode.Install == nil || !*got.VSCode.Install || strings.Join(got.VSCode.Extensions, ",") != "alpha.extension,zeta.extension" {
		t.Fatalf("vscode state = %+v", got.VSCode)
	}
	if got.MacOS.FinderShowAllFiles == nil || !*got.MacOS.FinderShowAllFiles || got.MacOS.DockAutohide == nil || *got.MacOS.DockAutohide || got.MacOS.ScreenshotLocation == nil || *got.MacOS.ScreenshotLocation != "/Users/example/Screenshots" || got.MacOS.KeyRepeat == nil || *got.MacOS.KeyRepeat != 2 || got.MacOS.TrackpadTapToClick == nil || !*got.MacOS.TrackpadTapToClick {
		t.Fatalf("macos state = %+v", got.MacOS)
	}
	for _, command := range runner.Commands {
		if command.Mutation {
			t.Fatalf("export command must be read-only: %+v", command)
		}
	}
}

func TestExportCommandWritesDetectedStateInsteadOfConfiguredState(t *testing.T) {
	setTestDarwin(t)
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile(filepath.Join(dir, "devstrap.toml"), []byte("version = 1\n[homebrew]\nformulae = [\"configured-only\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outputPath := filepath.Join(dir, "devstrap.generated.toml")
	command := exportCommand(&options{exportState: func(context.Context) (config.Config, error) {
		return config.Config{Version: config.Version, Homebrew: config.Homebrew{Formulae: []string{"detected-only"}}}, nil
	}})
	command.SetArgs([]string{"--output", outputPath})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "configured-only") || !strings.Contains(string(got), "detected-only") {
		t.Fatalf("exported config = %q", got)
	}
}

func TestExportCommandWritesDetectedStateWithoutAConfig(t *testing.T) {
	setTestDarwin(t)
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "devstrap.generated.toml")
	command := exportCommand(&options{
		discoverConfig: func(string) (string, error) {
			return "", errors.New("no devstrap configuration found (create devstrap.toml or run devstrap init)")
		},
		exportState: func(context.Context) (config.Config, error) {
			return config.Config{Version: config.Version, Homebrew: config.Homebrew{Formulae: []string{"detected-only"}}}, nil
		},
	})
	command.SetArgs([]string{"--output", outputPath})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "detected-only") {
		t.Fatalf("exported config = %q", got)
	}
}

func TestExportCommandRefusesExistingOrActiveConfiguration(t *testing.T) {
	setTestDarwin(t)
	dir := t.TempDir()
	t.Chdir(dir)
	activePath := filepath.Join(dir, "devstrap.toml")
	if err := os.WriteFile(activePath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	called := false
	detector := func(context.Context) (config.Config, error) {
		called = true
		return config.Config{Version: config.Version}, nil
	}
	for name, outputPath := range map[string]string{
		"active":   activePath,
		"existing": filepath.Join(dir, "already-exists.toml"),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "existing" {
				if err := os.WriteFile(outputPath, []byte("keep me"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			called = false
			command := exportCommand(&options{exportState: detector})
			command.SetArgs([]string{"--output", outputPath})
			err := command.Execute()
			if err == nil || ExitCode(err) != int(core.ExitInvalid) {
				t.Fatalf("export error = %v, exit code = %d", err, ExitCode(err))
			}
			if called {
				t.Fatal("detector called despite an unsafe destination")
			}
			if name == "existing" {
				got, readErr := os.ReadFile(outputPath)
				if readErr != nil || string(got) != "keep me" {
					t.Fatalf("existing output changed: %q, %v", got, readErr)
				}
			}
		})
	}
}

func setTestDarwin(t *testing.T) {
	t.Helper()
	previous := currentGOOS
	currentGOOS = "darwin"
	t.Cleanup(func() { currentGOOS = previous })
}

func TestOptionalOutputIgnoresOnlyAbsentSettings(t *testing.T) {
	runner := &execx.FakeRunner{RunFunc: func(_ context.Context, _ execx.Command) (execx.Result, error) {
		return execx.Result{ExitCode: 1}, errors.New("missing")
	}}
	_, present, err := optionalOutput(context.Background(), runner, "defaults", "read", "domain", "key")
	if err != nil || present {
		t.Fatalf("optional output = present %t, error %v", present, err)
	}
}

func TestWriteExportDoesNotDeleteAReplacementAfterWriteFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devstrap.generated.toml")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	replacement := &replacingFailedWriter{path: path, file: file}
	if err := writeExportFile(replacement, []byte("generated state")); err == nil {
		t.Fatal("writeExportFile() error = nil, want write failure")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "replacement" {
		t.Fatalf("replacement output = %q, want %q", got, "replacement")
	}
}

type replacingFailedWriter struct {
	path string
	file *os.File
}

func (w *replacingFailedWriter) Write([]byte) (int, error) {
	if err := w.file.Close(); err != nil {
		return 0, err
	}
	if err := os.Remove(w.path); err != nil {
		return 0, err
	}
	if err := os.WriteFile(w.path, []byte("replacement"), 0o600); err != nil {
		return 0, err
	}
	return 0, errors.New("simulated write failure")
}

func (w *replacingFailedWriter) Close() error { return w.file.Close() }
