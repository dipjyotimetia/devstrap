package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/engine"
)

type fakePrompter struct {
	interactive bool
	profile     string
	confirmed   bool
	err         error
	accessible  []bool
	selects     int
	confirms    int
}

func (p *fakePrompter) Interactive(io.Reader) bool { return p.interactive }

func (p *fakePrompter) SelectProfile(_ io.Reader, _ io.Writer, _ []config.Template, options promptOptions) (string, error) {
	p.selects++
	p.accessible = append(p.accessible, options.Accessible)
	return p.profile, p.err
}

func (p *fakePrompter) ConfirmApply(_ io.Reader, _ io.Writer, options promptOptions) (bool, error) {
	p.confirms++
	p.accessible = append(p.accessible, options.Accessible)
	return p.confirmed, p.err
}

func TestInitUsesInjectableAccessiblePromptAndDoesNotWriteWhenCancelled(t *testing.T) {
	setTestDarwin(t)
	destination := filepath.Join(t.TempDir(), "devstrap.toml")
	prompt := &fakePrompter{interactive: true, profile: "Go"}
	root := newRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{}, &options{prompter: prompt})
	root.SetArgs([]string{"--accessible", "init", "--output", destination})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(destination)
	if err != nil || !strings.Contains(string(contents), `go = "1.26"`) {
		t.Fatalf("init contents=%q err=%v", contents, err)
	}
	if prompt.selects != 1 || len(prompt.accessible) != 1 || !prompt.accessible[0] {
		t.Fatalf("prompt calls=%d accessible=%v", prompt.selects, prompt.accessible)
	}

	cancelled := filepath.Join(t.TempDir(), "cancelled.toml")
	root = newRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{}, &options{prompter: &fakePrompter{interactive: true, err: errors.New("cancelled")}})
	root.SetArgs([]string{"init", "--output", cancelled})
	if err := root.Execute(); err == nil {
		t.Fatal("init prompt cancellation succeeded")
	}
	if _, err := os.Lstat(cancelled); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled init wrote %q: %v", cancelled, err)
	}
}

func TestHuhPrompterUsesConfiguredStreamsInAccessibleMode(t *testing.T) {
	prompt := huhPrompter{}
	var profileOutput bytes.Buffer
	profile, err := prompt.SelectProfile(strings.NewReader("3\n"), &profileOutput, config.Templates(), promptOptions{Accessible: true, Color: false})
	if err != nil || profile != "Go" {
		t.Fatalf("profile=%q err=%v output=%q", profile, err, profileOutput.String())
	}
	if strings.Contains(profileOutput.String(), "\x1b[") {
		t.Fatalf("no-color profile prompt contains ANSI: %q", profileOutput.String())
	}

	var confirmationOutput bytes.Buffer
	confirmed, err := prompt.ConfirmApply(strings.NewReader("y\n"), &confirmationOutput, promptOptions{Accessible: true, Color: false})
	if err != nil || !confirmed {
		t.Fatalf("confirmed=%t err=%v output=%q", confirmed, err, confirmationOutput.String())
	}
	if strings.Contains(confirmationOutput.String(), "\x1b[") {
		t.Fatalf("no-color confirmation prompt contains ANSI: %q", confirmationOutput.String())
	}
}

func TestApplyConfirmationUsesPromptAndFailsClosedWithoutInteraction(t *testing.T) {
	setTestDarwin(t)
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(prompt *fakePrompter, args ...string) (*namedCLIProvider, error) {
		provider := &namedCLIProvider{name: "alpha"}
		root := newRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{}, &options{
			parallelism: 1,
			prompter:    prompt,
			providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
				return []engine.Provider{provider}, map[string]engine.Provider{"alpha": provider}
			},
		})
		root.SetContext(context.Background())
		root.SetArgs(append([]string{"--config", configPath}, args...))
		return provider, root.Execute()
	}

	declined := &fakePrompter{interactive: true, confirmed: false}
	provider, err := run(declined, "--accessible", "apply")
	if ExitCode(err) != int(core.ExitCancelled) || provider.applied != 0 || declined.confirms != 1 || len(declined.accessible) != 1 || !declined.accessible[0] {
		t.Fatalf("declined err=%v applied=%d prompts=%d accessible=%v", err, provider.applied, declined.confirms, declined.accessible)
	}

	accepted := &fakePrompter{interactive: true, confirmed: true}
	provider, err = run(accepted, "apply")
	if err != nil || provider.applied != 1 || accepted.confirms != 1 {
		t.Fatalf("accepted err=%v applied=%d prompts=%d", err, provider.applied, accepted.confirms)
	}

	bypass := &fakePrompter{interactive: false, confirmed: false}
	provider, err = run(bypass, "apply", "--yes")
	if err != nil || provider.applied != 1 || bypass.confirms != 0 {
		t.Fatalf("yes err=%v applied=%d prompts=%d", err, provider.applied, bypass.confirms)
	}

	nonInteractive := &fakePrompter{interactive: false, confirmed: true}
	provider, err = run(nonInteractive, "apply")
	if ExitCode(err) != int(core.ExitInvalid) || provider.applied != 0 || nonInteractive.confirms != 0 {
		t.Fatalf("non-interactive err=%v applied=%d prompts=%d", err, provider.applied, nonInteractive.confirms)
	}
}
