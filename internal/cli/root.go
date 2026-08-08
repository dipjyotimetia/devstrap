// Package cli exposes Devstrap's command-line interface.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/engine"
	"github.com/dipjyotimetia/devstrap/internal/execx"
	"github.com/dipjyotimetia/devstrap/internal/logging"
	"github.com/dipjyotimetia/devstrap/internal/output"
	"github.com/dipjyotimetia/devstrap/internal/providers"
)

var Version = "dev"

type options struct {
	configPath                 string
	logLevel, logFormat        string
	json, noColor, dryRun, yes bool
	parallelism                int
}
type CodedError struct {
	Code core.ExitCode
	Err  error
}

func (e CodedError) Error() string { return e.Err.Error() }
func (e CodedError) Unwrap() error { return e.Err }
func ExitCode(err error) int {
	var coded CodedError
	if errors.As(err, &coded) {
		return int(coded.Code)
	}
	return int(core.ExitInvalid)
}

func NewRoot(in io.Reader, out, errOut io.Writer) *cobra.Command {
	o := &options{parallelism: 4}
	root := &cobra.Command{Use: "devstrap", Short: "Declarative macOS workstation setup", SilenceUsage: true, SilenceErrors: true}
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	root.PersistentFlags().StringVarP(&o.configPath, "config", "c", "", "configuration file")
	root.PersistentFlags().BoolVar(&o.json, "json", false, "render machine-readable JSON")
	root.PersistentFlags().BoolVar(&o.noColor, "no-color", false, "disable colour output")
	root.PersistentFlags().BoolVar(&o.dryRun, "dry-run", false, "show mutations without executing them")
	root.PersistentFlags().BoolVarP(&o.yes, "yes", "y", false, "approve apply without a prompt")
	root.PersistentFlags().IntVarP(&o.parallelism, "parallelism", "p", 4, "maximum independent operations")
	root.PersistentFlags().StringVar(&o.logLevel, "log-level", "warn", "structured log level: debug, info, warn, error")
	root.PersistentFlags().StringVar(&o.logFormat, "log-format", "json", "structured log format: json or text")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		logger, err := logging.New(logging.Options{Level: o.logLevel, Format: o.logFormat, Writer: cmd.ErrOrStderr()})
		if err != nil {
			return CodedError{core.ExitInvalid, err}
		}
		cmd.SetContext(logging.WithLogger(cmd.Context(), logger.With("run_id", logging.NewRunID(), "command_path", cmd.CommandPath())))
		return nil
	}
	root.AddCommand(initCommand(o), validateCommand(o), planCommand(o, "plan", false), planCommand(o, "diff", true), planCommand(o, "status", false), providersCommand(), applyCommand(o), doctorCommand(o), exportCommand(o), completionCommand(root), &cobra.Command{Use: "version", RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), Version)
		return err
	}})
	return root
}

func requireMacOS() error {
	if runtime.GOOS != "darwin" {
		return CodedError{core.ExitUnsupported, fmt.Errorf("devstrap v0.1 supports macOS only (running on %s)", runtime.GOOS)}
	}
	return nil
}
func load(o *options) (config.Config, error) {
	if err := requireMacOS(); err != nil {
		return config.Config{}, err
	}
	path, err := config.Discover(o.configPath)
	if err != nil {
		return config.Config{}, CodedError{core.ExitInvalid, err}
	}
	cfg, err := config.Load(path)
	if err != nil {
		return config.Config{}, CodedError{core.ExitInvalid, err}
	}
	return cfg, nil
}
func providerSet(cfg config.Config, dryRun bool, logger *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
	runner := execx.SystemRunner{DryRun: dryRun, Logger: logger.With("component", "runner")}
	items := []engine.Provider{providers.NewHomebrew(cfg, runner), providers.NewMise(cfg, runner), providers.NewGit(cfg, runner), providers.NewGitHub(cfg, runner), providers.NewVSCode(cfg, runner), providers.NewMacOS(cfg, runner)}
	byName := map[string]engine.Provider{}
	for _, item := range items {
		byName[item.Name()] = item
	}
	return items, byName
}
func build(ctx context.Context, o *options) (core.Plan, map[string]engine.Provider, error) {
	cfg, err := load(o)
	if err != nil {
		return core.Plan{}, nil, err
	}
	all, byName := providerSet(cfg, o.dryRun, logging.FromContext(ctx))
	return engine.BuildPlan(ctx, all), byName, nil
}

func validateCommand(o *options) *cobra.Command {
	return &cobra.Command{Use: "validate", Short: "Validate configuration without providers", RunE: func(cmd *cobra.Command, args []string) error {
		_, err := load(o)
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Configuration is valid.")
		}
		return err
	}}
}
func planCommand(o *options, use string, check bool) *cobra.Command {
	checkRequested := false
	command := &cobra.Command{Use: use, Short: "Detect workstation state and show the reconciliation plan", RunE: func(cmd *cobra.Command, args []string) error {
		plan, _, err := build(cmd.Context(), o)
		if err != nil {
			return err
		}
		if err := output.RenderPlan(cmd.OutOrStdout(), plan, o.json, !o.noColor); err != nil {
			return err
		}
		if (check || checkRequested) && plan.HasChanges() {
			return CodedError{core.ExitChanges, fmt.Errorf("declared state differs from workstation")}
		}
		return nil
	}}
	if use == "plan" {
		command.Flags().BoolVar(&checkRequested, "check", false, "exit 4 when changes are planned")
	}
	return command
}
func providersCommand() *cobra.Command {
	return &cobra.Command{Use: "providers", Short: "List built-in providers", RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireMacOS(); err != nil {
			return err
		}
		for _, name := range []string{"homebrew", "mise", "git", "github", "vscode", "macos"} {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
				return err
			}
		}
		return nil
	}}
}

func applyCommand(o *options) *cobra.Command {
	return &cobra.Command{Use: "apply", Short: "Apply the declared workstation plan", RunE: func(cmd *cobra.Command, args []string) error {
		plan, byName, err := build(cmd.Context(), o)
		if err != nil {
			return err
		}
		if err := output.RenderPlan(cmd.OutOrStdout(), plan, o.json, !o.noColor); err != nil {
			return err
		}
		if !plan.HasChanges() {
			return nil
		}
		if !o.dryRun && !o.yes {
			stat, _ := os.Stdin.Stat()
			if stat == nil || stat.Mode()&os.ModeCharDevice == 0 {
				return CodedError{core.ExitInvalid, fmt.Errorf("non-interactive apply requires --yes")}
			}
			if _, err := fmt.Fprint(cmd.OutOrStdout(), "Apply these changes? [y/N] "); err != nil {
				return err
			}
			answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			answer = strings.ToLower(strings.TrimSpace(answer))
			if answer != "y" && answer != "yes" {
				return CodedError{core.ExitCancelled, fmt.Errorf("apply cancelled")}
			}
		}
		nodes := []engine.Node{}
		for _, change := range plan.Changes {
			if change.Action != core.ActionCreate && change.Action != core.ActionUpdate {
				continue
			}
			change := change
			provider := byName[change.Resource.Provider]
			nodes = append(nodes, engine.Node{ID: change.Resource.String(), Serial: change.Resource.Provider == "homebrew" || change.Resource.Provider == "mise" || change.Resource.Provider == "macos", Run: func(ctx context.Context) error {
				if err := provider.Apply(ctx, change); err != nil {
					return err
				}
				if o.dryRun {
					return nil
				}
				return provider.Verify(ctx, change)
			}})
		}
		result := engine.Execute(cmd.Context(), nodes, o.parallelism)
		if result.Err != nil {
			return CodedError{core.ExitApplyFailed, result.Err}
		}
		if len(result.Failed) > 0 {
			return CodedError{core.ExitApplyFailed, fmt.Errorf("apply failed for %s", strings.Join(result.Failed, ", "))}
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Applied %d change(s).\n", len(result.Completed))
		return err
	}}
}

func doctorCommand(o *options) *cobra.Command {
	var selected string
	command := &cobra.Command{Use: "doctor", Short: "Report prerequisite and configuration diagnostics", RunE: func(cmd *cobra.Command, args []string) error {
		plan, byName, err := build(cmd.Context(), o)
		if err != nil {
			return err
		}
		if selected != "" {
			if _, ok := byName[selected]; !ok {
				return CodedError{core.ExitInvalid, fmt.Errorf("unknown provider %q", selected)}
			}
			filtered := []core.Diagnostic{}
			for _, diagnostic := range plan.Diagnostics {
				if diagnostic.Provider == selected {
					filtered = append(filtered, diagnostic)
				}
			}
			plan.Diagnostics = filtered
		}
		return output.RenderPlan(cmd.OutOrStdout(), plan, o.json, !o.noColor)
	}}
	command.Flags().StringVar(&selected, "provider", "", "limit diagnostics to one provider")
	return command
}

func exportCommand(o *options) *cobra.Command {
	var destination string
	command := &cobra.Command{Use: "export", Short: "Export supported non-sensitive detected state", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := load(o)
		if err != nil {
			return err
		}
		if destination == "" {
			destination = "devstrap.generated.toml"
		}
		if _, err := os.Stat(destination); err == nil {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s", destination)}
		}
		if o.configPath != "" && filepath.Clean(destination) == filepath.Clean(o.configPath) {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite active configuration")}
		}
		if err := os.WriteFile(destination, []byte(exportTOML(cfg)), 0o600); err != nil {
			return err
		}
		_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), destination)
		return writeErr
	}}
	command.Flags().StringVarP(&destination, "output", "o", "", "output path (must not exist)")
	return command
}
func exportTOML(cfg config.Config) string {
	var b strings.Builder
	b.WriteString("version = 1\n")
	if len(cfg.Homebrew.Formulae) > 0 {
		b.WriteString("[homebrew]\nformulae = [")
		for i, name := range sortedStrings(cfg.Homebrew.Formulae) {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%q", name)
		}
		b.WriteString("]\n")
	}
	if len(cfg.Mise.Tools) > 0 {
		b.WriteString("[mise.tools]\n")
		for _, name := range sortedStrings(mapKeys(cfg.Mise.Tools)) {
			fmt.Fprintf(&b, "%s = %q\n", name, cfg.Mise.Tools[name])
		}
	}
	return b.String()
}
func mapKeys(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	return result
}
func sortedStrings(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return result
}

func initCommand(o *options) *cobra.Command {
	var destination, template string
	command := &cobra.Command{Use: "init", Short: "Create a starter devstrap.toml", RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireMacOS(); err != nil {
			return err
		}
		if _, err := os.Stat(destination); err == nil {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s", destination)}
		}
		templates := config.Templates()
		if template == "" {
			choices := make([]huh.Option[string], 0, len(templates))
			for _, item := range templates {
				choices = append(choices, huh.NewOption(item.Name, item.Name))
			}
			if err := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Workstation profile").Options(choices...).Value(&template))).Run(); err != nil {
				return err
			}
		}
		for _, item := range templates {
			if item.Name == template {
				if err := os.WriteFile(destination, []byte(item.TOML), 0o600); err != nil {
					return err
				}
				_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), destination)
				return writeErr
			}
		}
		return CodedError{core.ExitInvalid, fmt.Errorf("unknown template %q", template)}
	}}
	command.Flags().StringVarP(&destination, "output", "o", "devstrap.toml", "starter configuration path")
	command.Flags().StringVar(&template, "template", "", "template name")
	return command
}
func completionCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{Use: "completion [bash|zsh|fish]", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "bash":
			return root.GenBashCompletion(cmd.OutOrStdout())
		case "zsh":
			return root.GenZshCompletion(cmd.OutOrStdout())
		case "fish":
			return root.GenFishCompletion(cmd.OutOrStdout(), true)
		default:
			return fmt.Errorf("unsupported shell %q", args[0])
		}
	}}
}
