package cli

import (
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/dipjyotimetia/devstrap/internal/config"
)

// promptOptions applies consistently to every interactive Huh form.
type promptOptions struct {
	Accessible bool
	Color      bool
}

// prompter is the CLI boundary for interactive input. It keeps Huh out of
// command orchestration and makes prompt behavior deterministic in tests.
type prompter interface {
	Interactive(io.Reader) bool
	SelectProfile(io.Reader, io.Writer, []config.Template, promptOptions) (string, error)
	ConfirmApply(io.Reader, io.Writer, promptOptions) (bool, error)
}

type huhPrompter struct{}

func (huhPrompter) Interactive(input io.Reader) bool {
	file, ok := input.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (huhPrompter) SelectProfile(input io.Reader, output io.Writer, templates []config.Template, options promptOptions) (string, error) {
	selected := ""
	choices := make([]huh.Option[string], 0, len(templates))
	for _, template := range templates {
		choices = append(choices, huh.NewOption(template.Name, template.Name))
	}
	form := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Workstation profile").Options(choices...).Value(&selected))).
		WithAccessible(options.Accessible).
		WithInput(input).
		WithOutput(output)
	configurePrompt(form, input, output, options)
	return selected, form.Run()
}

func (huhPrompter) ConfirmApply(input io.Reader, output io.Writer, options promptOptions) (bool, error) {
	confirmed := false
	form := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Apply these changes?").Value(&confirmed))).
		WithAccessible(options.Accessible).
		WithInput(input).
		WithOutput(output)
	configurePrompt(form, input, output, options)
	return confirmed, form.Run()
}

func configurePrompt(form *huh.Form, input io.Reader, output io.Writer, options promptOptions) {
	if options.Color {
		return
	}
	form.WithTheme(huh.ThemeFunc(huh.ThemeBase))
	form.WithProgramOptions(
		tea.WithInput(input),
		tea.WithOutput(output),
		tea.WithColorProfile(colorprofile.NoTTY),
	)
}
