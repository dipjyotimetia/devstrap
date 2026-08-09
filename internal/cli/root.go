// Package cli exposes Devstrap's command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/engine"
	"github.com/dipjyotimetia/devstrap/internal/execx"
	"github.com/dipjyotimetia/devstrap/internal/logging"
	"github.com/dipjyotimetia/devstrap/internal/output"
	"github.com/dipjyotimetia/devstrap/internal/providers"
)

var (
	Version     = "dev"
	currentGOOS = runtime.GOOS
)

type options struct {
	configPath           string
	profile              string
	logLevel, logFormat  string
	json, noColor, quiet bool
	accessible           bool
	dryRun, yes          bool
	adoptSSHConfig       bool
	adoptZshConfig       bool
	allowSSHWildcard     bool
	parallelism          int
	discoverConfig       func(string) (string, error)
	exportState          func(context.Context) (config.Config, error)
	providerFactory      func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider)
	prompter             prompter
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
	return newRoot(in, out, errOut, nil)
}

func newRoot(in io.Reader, out, errOut io.Writer, overrides *options) *cobra.Command {
	o := &options{parallelism: 4, logLevel: "warn", logFormat: "json", discoverConfig: config.Discover, providerFactory: defaultProviderSet, prompter: huhPrompter{}}
	if overrides != nil {
		if overrides.parallelism != 0 {
			o.parallelism = overrides.parallelism
		}
		if overrides.discoverConfig != nil {
			o.discoverConfig = overrides.discoverConfig
		}
		if overrides.exportState != nil {
			o.exportState = overrides.exportState
		}
		if overrides.providerFactory != nil {
			o.providerFactory = overrides.providerFactory
		}
		if overrides.prompter != nil {
			o.prompter = overrides.prompter
		}
		if overrides.logLevel != "" {
			o.logLevel = overrides.logLevel
		}
		if overrides.logFormat != "" {
			o.logFormat = overrides.logFormat
		}
	}
	root := &cobra.Command{Use: "devstrap", Short: "Declarative macOS workstation setup", SilenceUsage: true, SilenceErrors: true}
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	root.PersistentFlags().StringVarP(&o.configPath, "config", "c", "", "configuration file")
	root.PersistentFlags().StringVar(&o.profile, "profile", "", "development profile")
	root.PersistentFlags().BoolVar(&o.json, "json", false, "render machine-readable JSON")
	root.PersistentFlags().BoolVar(&o.noColor, "no-color", false, "disable colour output")
	root.PersistentFlags().BoolVar(&o.accessible, "accessible", false, "use accessible interactive prompts")
	root.PersistentFlags().BoolVarP(&o.quiet, "quiet", "q", false, "suppress non-essential output")
	root.PersistentFlags().BoolVar(&o.dryRun, "dry-run", false, "show mutations without executing them")
	root.PersistentFlags().BoolVarP(&o.yes, "yes", "y", false, "approve apply without a prompt")
	root.PersistentFlags().IntVarP(&o.parallelism, "parallelism", "p", 4, "maximum independent operations")
	root.PersistentFlags().StringVar(&o.logLevel, "log-level", o.logLevel, "structured log level: debug, info, warn, error")
	root.PersistentFlags().StringVar(&o.logFormat, "log-format", o.logFormat, "structured log format: json or text")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		logger, err := logging.New(logging.Options{Level: o.logLevel, Format: o.logFormat, Writer: cmd.ErrOrStderr()})
		if err != nil {
			return CodedError{core.ExitInvalid, err}
		}
		cmd.SetContext(logging.WithLogger(cmd.Context(), logger.With("run_id", logging.NewRunID(), "command_path", cmd.CommandPath())))
		return nil
	}
	root.AddCommand(initCommand(o), validateCommand(o), planCommand(o, "plan", false), planCommand(o, "diff", true), planCommand(o, "status", false), providersCommand(o), profilesCommand(o), applyCommand(o), doctorCommand(o), exportCommand(o), completionCommand(root), &cobra.Command{Use: "version", RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), Version)
		return err
	}})
	return root
}

func requireMacOS() error {
	if currentGOOS != "darwin" {
		return CodedError{core.ExitUnsupported, fmt.Errorf("devstrap v0.1 supports macOS only (running on %s)", currentGOOS)}
	}
	return nil
}
func load(o *options) (config.Config, error) {
	if err := requireMacOS(); err != nil {
		return config.Config{}, err
	}
	if o.profile != "" {
		return config.Config{}, CodedError{core.ExitInvalid, fmt.Errorf("--profile is currently supported only with devstrap init")}
	}
	discover := o.discoverConfig
	if discover == nil {
		discover = config.Discover
	}
	path, err := discover(o.configPath)
	if err != nil {
		return config.Config{}, CodedError{core.ExitInvalid, err}
	}
	cfg, err := config.Load(path)
	if err != nil {
		return config.Config{}, CodedError{core.ExitInvalid, err}
	}
	return cfg, nil
}
func defaultProviderSet(cfg config.Config, dryRun bool, logger *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
	runner := execx.SystemRunner{DryRun: dryRun, Logger: logger.With("component", "runner")}
	files := execx.SystemFiles{DryRunMode: dryRun, Logger: logger.With("component", "filesystem")}
	items := []engine.Provider{providers.NewHomebrew(cfg, runner), providers.NewMise(cfg, runner), providers.NewGit(cfg, runner), providers.NewGitHub(cfg, runner), providers.NewSSH(cfg, files), providers.NewVSCode(cfg, runner), providers.NewMacOS(cfg, runner), providers.NewZsh(cfg, files, runner)}
	byName := map[string]engine.Provider{}
	for _, item := range items {
		byName[item.Name()] = item
	}
	return items, byName
}
func build(ctx context.Context, o *options, target string) (core.Plan, map[string]engine.Provider, error) {
	cfg, err := load(o)
	if err != nil {
		return core.Plan{}, nil, err
	}
	factory := o.providerFactory
	if factory == nil {
		factory = defaultProviderSet
	}
	all, byName := factory(cfg, o.dryRun, logging.FromContext(ctx))
	if target != "" {
		provider, ok := byName[target]
		if !ok {
			return core.Plan{}, nil, CodedError{core.ExitInvalid, fmt.Errorf("unknown provider %q", target)}
		}
		return engine.BuildPlan(ctx, []engine.Provider{provider}), map[string]engine.Provider{target: provider}, nil
	}
	return engine.BuildPlan(ctx, all), byName, nil
}

func renderPlan(writer io.Writer, plan core.Plan, o *options) error {
	if o.quiet && !o.json {
		return nil
	}
	return output.RenderPlan(writer, plan, renderOptions(o))
}

func renderOptions(o *options) output.RenderOptions {
	return output.RenderOptions{JSON: o.json, Color: !o.noColor}
}

func validateCommand(o *options) *cobra.Command {
	return &cobra.Command{Use: "validate", Short: "Validate configuration without providers", RunE: func(cmd *cobra.Command, args []string) error {
		_, err := load(o)
		if err == nil && (!o.quiet || o.json) {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Configuration is valid.")
		}
		return err
	}}
}
func planCommand(o *options, use string, check bool) *cobra.Command {
	var checkRequested bool
	var target string
	command := &cobra.Command{Use: use, Short: "Detect workstation state and show the reconciliation plan", RunE: func(cmd *cobra.Command, args []string) error {
		plan, byName, err := build(cmd.Context(), o, target)
		if err != nil {
			return err
		}
		if err := renderReconciliationView(cmd.OutOrStdout(), plan, byName, o, use); err != nil {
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
	command.Flags().StringVar(&target, "target", "", "limit reconciliation to one provider")
	return command
}

func renderReconciliationView(writer io.Writer, plan core.Plan, providers map[string]engine.Provider, o *options, view string) error {
	if o.quiet && !o.json {
		return nil
	}
	switch view {
	case "diff":
		return output.RenderDiff(writer, plan, renderOptions(o))
	case "status":
		names := make([]string, 0, len(providers))
		for name := range providers {
			names = append(names, name)
		}
		return output.RenderStatus(writer, plan, names, renderOptions(o))
	default:
		return output.RenderPlan(writer, plan, renderOptions(o))
	}
}
func providersCommand(o *options) *cobra.Command {
	return &cobra.Command{Use: "providers", Short: "List built-in providers", RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireMacOS(); err != nil {
			return err
		}
		if o.quiet && !o.json {
			return nil
		}
		for _, name := range []string{"homebrew", "mise", "git", "github", "ssh", "vscode", "macos", "zsh"} {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
				return err
			}
		}
		return nil
	}}
}

func profilesCommand(o *options) *cobra.Command {
	return &cobra.Command{Use: "profiles", Short: "List starter development profiles", RunE: func(cmd *cobra.Command, args []string) error {
		if o.quiet && !o.json {
			return nil
		}
		profiles := config.Templates()
		if o.json {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(profiles)
		}
		for _, profile := range profiles {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), profile.Name); err != nil {
				return err
			}
		}
		return nil
	}}
}

func applyCommand(o *options) *cobra.Command {
	var target string
	command := &cobra.Command{Use: "apply", Short: "Apply the declared workstation plan", RunE: func(cmd *cobra.Command, args []string) error {
		plan, byName, err := build(cmd.Context(), o, target)
		if err != nil {
			return err
		}
		if err := renderPlan(cmd.OutOrStdout(), plan, o); err != nil {
			return err
		}
		if !plan.HasChanges() {
			return nil
		}
		if ssh, ok := byName["ssh"].(*providers.SSH); ok {
			ssh.AuthorizeAdoption(o.adoptSSHConfig, o.allowSSHWildcard)
		}
		if zsh, ok := byName["zsh"].(*providers.Zsh); ok {
			zsh.AuthorizeAdoption(o.adoptZshConfig)
		}
		if !o.dryRun && !o.yes {
			prompt := o.prompter
			if o.json || !prompt.Interactive(cmd.InOrStdin()) {
				return CodedError{core.ExitInvalid, fmt.Errorf("non-interactive apply requires --yes")}
			}
			confirmed, err := prompt.ConfirmApply(cmd.InOrStdin(), cmd.OutOrStdout(), promptOptions{Accessible: o.accessible, Color: !o.noColor})
			if err != nil {
				return CodedError{core.ExitCancelled, err}
			}
			if !confirmed {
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
			nodes = append(nodes, engine.Node{ID: change.Resource.String(), Serial: change.Resource.Provider == "homebrew" || change.Resource.Provider == "mise" || change.Resource.Provider == "macos" || change.Resource.Provider == "ssh" || change.Resource.Provider == "zsh", Run: func(ctx context.Context) error {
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
			return CodedError{core.ExitApplyFailed, fmt.Errorf("apply failed: %s", formatExecutionFailures(result))}
		}
		if o.quiet || o.json {
			return nil
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Applied %d change(s).\n", len(result.Completed))
		return err
	}}
	command.Flags().StringVar(&target, "target", "", "limit reconciliation to one provider")
	command.Flags().BoolVar(&o.adoptSSHConfig, "adopt-ssh-config", false, "allow adding a Devstrap-managed block to an existing SSH config")
	command.Flags().BoolVar(&o.adoptZshConfig, "adopt-zsh-config", false, "allow adding a Devstrap-managed block to an existing Zsh config")
	command.Flags().BoolVar(&o.allowSSHWildcard, "allow-ssh-wildcard", false, "allow first creation of an explicit Host * SSH policy")
	return command
}

func formatExecutionFailures(result engine.ExecutionResult) string {
	parts := make([]string, 0, len(result.Failed))
	for _, id := range result.Failed {
		if err := result.Errors[id]; err != nil {
			parts = append(parts, id+": "+err.Error())
			continue
		}
		parts = append(parts, id)
	}
	return strings.Join(parts, "; ")
}

func doctorCommand(o *options) *cobra.Command {
	var target, provider string
	command := &cobra.Command{Use: "doctor", Short: "Report prerequisite and configuration diagnostics", RunE: func(cmd *cobra.Command, args []string) error {
		selected, err := selectedTarget(target, provider)
		if err != nil {
			return CodedError{core.ExitInvalid, err}
		}
		plan, _, err := build(cmd.Context(), o, selected)
		if err != nil {
			return err
		}
		return renderPlan(cmd.OutOrStdout(), plan, o)
	}}
	command.Flags().StringVar(&target, "target", "", "limit diagnostics to one provider")
	command.Flags().StringVar(&provider, "provider", "", "limit diagnostics to one provider (deprecated: use --target)")
	return command
}

func selectedTarget(target, provider string) (string, error) {
	if target != "" && provider != "" && target != provider {
		return "", fmt.Errorf("--target and --provider must identify the same provider")
	}
	if target != "" {
		return target, nil
	}
	return provider, nil
}

func exportCommand(o *options) *cobra.Command {
	var destination string
	command := &cobra.Command{Use: "export", Short: "Export supported non-sensitive detected state", RunE: func(cmd *cobra.Command, args []string) error {
		activeConfig, err := o.activeConfigPath()
		if err != nil {
			return err
		}
		if destination == "" {
			destination = "devstrap.generated.toml"
		}
		if activeConfig != "" && samePath(destination, activeConfig) {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite active configuration")}
		}
		if _, err := os.Lstat(destination); err == nil {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s", destination)}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		state, err := o.detectExportState(cmd.Context())
		if err != nil {
			return err
		}
		if err := writeExport(destination, []byte(exportTOML(state))); err != nil {
			if errors.Is(err, os.ErrExist) {
				return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s", destination)}
			}
			return err
		}
		logging.FromContext(cmd.Context()).Info("export_finished", "output_path", destination)
		_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), destination)
		return writeErr
	}}
	command.Flags().StringVarP(&destination, "output", "o", "", "output path (must not exist)")
	return command
}

func (o *options) activeConfigPath() (string, error) {
	if err := requireMacOS(); err != nil {
		return "", err
	}
	if o.profile != "" {
		return "", CodedError{core.ExitInvalid, fmt.Errorf("--profile is currently supported only with devstrap init")}
	}
	discover := config.Discover
	if o.discoverConfig != nil {
		discover = o.discoverConfig
	}
	path, err := discover(o.configPath)
	if err != nil {
		if o.configPath == "" && err.Error() == "no devstrap configuration found (create devstrap.toml or run devstrap init)" {
			return "", nil
		}
		return "", CodedError{core.ExitInvalid, err}
	}
	return path, nil
}

func (o *options) detectExportState(ctx context.Context) (config.Config, error) {
	if o.exportState != nil {
		return o.exportState(ctx)
	}
	runner := execx.SystemRunner{Logger: logging.FromContext(ctx).With("component", "runner")}
	return detectExportState(ctx, runner)
}

// writeExport uses exclusive creation so it never follows or replaces an
// existing output path. On a write failure the incomplete file is deliberately
// retained: removing by path could delete a replacement created after us.
func writeExport(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	return writeExportFile(file, data)
}

func writeExportFile(file io.WriteCloser, data []byte) error {
	written, err := file.Write(data)
	if err == nil && written != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

func samePath(left, right string) bool {
	canonicalLeft, leftErr := canonicalPath(left)
	canonicalRight, rightErr := canonicalPath(right)
	return leftErr == nil && rightErr == nil && canonicalLeft == canonicalRight
}

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return abs, nil
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}
func exportTOML(cfg config.Config) string {
	var b strings.Builder
	b.WriteString("version = 1\n")
	if len(cfg.Homebrew.Formulae) > 0 || len(cfg.Homebrew.Casks) > 0 {
		b.WriteString("[homebrew]\nformulae = [")
		b.WriteString(tomlStrings(cfg.Homebrew.Formulae))
		b.WriteString("]\n")
		b.WriteString("casks = [")
		b.WriteString(tomlStrings(cfg.Homebrew.Casks))
		b.WriteString("]\n")
	}
	if len(cfg.Mise.Tools) > 0 {
		b.WriteString("[mise.tools]\n")
		for _, name := range sortedStrings(mapKeys(cfg.Mise.Tools)) {
			fmt.Fprintf(&b, "%s = %s\n", tomlKey(name), tomlQuote(cfg.Mise.Tools[name]))
		}
	}
	if cfg.Git.DefaultBranch != nil || cfg.Git.AutoCRLF != nil || cfg.Git.PullRebase != nil {
		b.WriteString("[git]\n")
		if cfg.Git.DefaultBranch != nil {
			fmt.Fprintf(&b, "default_branch = %s\n", tomlQuote(*cfg.Git.DefaultBranch))
		}
		if cfg.Git.AutoCRLF != nil {
			fmt.Fprintf(&b, "autocrlf = %s\n", tomlQuote(*cfg.Git.AutoCRLF))
		}
		if cfg.Git.PullRebase != nil {
			fmt.Fprintf(&b, "pull_rebase = %t\n", *cfg.Git.PullRebase)
		}
	}
	if cfg.VSCode.Install != nil || len(cfg.VSCode.Extensions) > 0 {
		b.WriteString("[vscode]\n")
		if cfg.VSCode.Install != nil {
			fmt.Fprintf(&b, "install = %t\n", *cfg.VSCode.Install)
		}
		if len(cfg.VSCode.Extensions) > 0 {
			b.WriteString("extensions = [")
			b.WriteString(tomlStrings(cfg.VSCode.Extensions))
			b.WriteString("]\n")
		}
	}
	if cfg.MacOS.FinderShowAllFiles != nil || cfg.MacOS.DockAutohide != nil || cfg.MacOS.ScreenshotLocation != nil || cfg.MacOS.KeyRepeat != nil || cfg.MacOS.TrackpadTapToClick != nil {
		b.WriteString("[macos]\n")
		if cfg.MacOS.FinderShowAllFiles != nil {
			fmt.Fprintf(&b, "finder_show_all_files = %t\n", *cfg.MacOS.FinderShowAllFiles)
		}
		if cfg.MacOS.DockAutohide != nil {
			fmt.Fprintf(&b, "dock_autohide = %t\n", *cfg.MacOS.DockAutohide)
		}
		if cfg.MacOS.ScreenshotLocation != nil {
			fmt.Fprintf(&b, "screenshot_location = %s\n", tomlQuote(*cfg.MacOS.ScreenshotLocation))
		}
		if cfg.MacOS.KeyRepeat != nil {
			fmt.Fprintf(&b, "key_repeat = %d\n", *cfg.MacOS.KeyRepeat)
		}
		if cfg.MacOS.TrackpadTapToClick != nil {
			fmt.Fprintf(&b, "trackpad_tap_to_click = %t\n", *cfg.MacOS.TrackpadTapToClick)
		}
	}
	return b.String()
}

// detectExportState reads only the explicitly supported v0.1 settings. It
// deliberately does not inspect generic Git configuration, GitHub auth, or
// any provider configuration that could contain credentials.
func detectExportState(ctx context.Context, runner execx.Runner) (config.Config, error) {
	state := config.Config{Version: config.Version}

	formulae, err := requiredOutput(ctx, runner, "brew", "list", "--formula", "--full-name")
	if err != nil {
		return config.Config{}, err
	}
	casks, err := requiredOutput(ctx, runner, "brew", "list", "--cask", "--full-name")
	if err != nil {
		return config.Config{}, err
	}
	state.Homebrew.Formulae = sortedUniqueStrings(outputLines(formulae))
	state.Homebrew.Casks = sortedUniqueStrings(outputLines(casks))

	mise, err := requiredOutput(ctx, runner, "mise", "ls", "--global", "--json")
	if err != nil {
		return config.Config{}, err
	}
	tools, err := parseMiseTools(mise)
	if err != nil {
		return config.Config{}, err
	}
	state.Mise.Tools = tools

	if value, present, err := optionalOutput(ctx, runner, "git", "config", "--global", "--get", "init.defaultBranch"); err != nil {
		return config.Config{}, err
	} else if present {
		state.Git.DefaultBranch = stringPointer(value)
	}
	if value, present, err := optionalOutput(ctx, runner, "git", "config", "--global", "--get", "core.autocrlf"); err != nil {
		return config.Config{}, err
	} else if present {
		state.Git.AutoCRLF = stringPointer(value)
	}
	if value, present, err := optionalOutput(ctx, runner, "git", "config", "--global", "--get", "pull.rebase"); err != nil {
		return config.Config{}, err
	} else if present {
		if parsed, ok := parseGitBool(value); ok {
			state.Git.PullRebase = &parsed
		}
	}

	if extensions, err := requiredOutput(ctx, runner, "code", "--list-extensions"); err != nil {
		return config.Config{}, err
	} else {
		installed := true
		state.VSCode.Install = &installed
		state.VSCode.Extensions = sortedUniqueStrings(outputLines(extensions))
	}

	if value, present, err := optionalOutput(ctx, runner, "defaults", "read", "com.apple.finder", "AppleShowAllFiles"); err != nil {
		return config.Config{}, err
	} else if present {
		if parsed, ok := parseDefaultsBool(value); ok {
			state.MacOS.FinderShowAllFiles = &parsed
		}
	}
	if value, present, err := optionalOutput(ctx, runner, "defaults", "read", "com.apple.dock", "autohide"); err != nil {
		return config.Config{}, err
	} else if present {
		if parsed, ok := parseDefaultsBool(value); ok {
			state.MacOS.DockAutohide = &parsed
		}
	}
	if value, present, err := optionalOutput(ctx, runner, "defaults", "read", "com.apple.screencapture", "location"); err != nil {
		return config.Config{}, err
	} else if present {
		state.MacOS.ScreenshotLocation = stringPointer(value)
	}
	if value, present, err := optionalOutput(ctx, runner, "defaults", "read", "NSGlobalDomain", "KeyRepeat"); err != nil {
		return config.Config{}, err
	} else if present {
		if parsed, err := strconv.Atoi(value); err == nil {
			state.MacOS.KeyRepeat = &parsed
		}
	}
	if value, present, err := optionalOutput(ctx, runner, "defaults", "read", "com.apple.AppleMultitouchTrackpad", "Clicking"); err != nil {
		return config.Config{}, err
	} else if present {
		if parsed, ok := parseDefaultsBool(value); ok {
			state.MacOS.TrackpadTapToClick = &parsed
		}
	}

	return state, nil
}

func requiredOutput(ctx context.Context, runner execx.Runner, program string, args ...string) (string, error) {
	result, err := runner.Run(ctx, execx.Command{Program: program, Args: args})
	if err != nil {
		return "", fmt.Errorf("detect %s: %w", program, err)
	}
	return strings.TrimSpace(result.Stdout), nil
}

func optionalOutput(ctx context.Context, runner execx.Runner, program string, args ...string) (string, bool, error) {
	result, err := runner.Run(ctx, execx.Command{Program: program, Args: args})
	if err != nil {
		if result.ExitCode == 1 {
			return "", false, nil
		}
		return "", false, fmt.Errorf("detect %s: %w", program, err)
	}
	value := strings.TrimSpace(result.Stdout)
	return value, value != "", nil
}

func outputLines(value string) []string {
	result := []string{}
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			result = append(result, line)
		}
	}
	return result
}

func parseMiseTools(value string) (map[string]string, error) {
	var listed map[string][]struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(value), &listed); err != nil {
		return nil, fmt.Errorf("parse mise global tools: %w", err)
	}
	tools := make(map[string]string, len(listed))
	for name, versions := range listed {
		if len(versions) != 1 || strings.TrimSpace(versions[0].Version) == "" {
			continue
		}
		tools[name] = versions[0].Version
	}
	return tools, nil
}

func parseGitBool(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes", "on", "1":
		return true, true
	case "false", "no", "off", "0":
		return false, true
	default:
		return false, false
	}
}

func parseDefaultsBool(value string) (bool, bool) {
	return parseGitBool(value)
}

func tomlStrings(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range sortedUniqueStrings(values) {
		quoted = append(quoted, tomlQuote(value))
	}
	return strings.Join(quoted, ", ")
}

func tomlKey(value string) string {
	if value == "" {
		return tomlQuote(value)
	}
	for _, runeValue := range value {
		if (runeValue < 'a' || runeValue > 'z') && (runeValue < 'A' || runeValue > 'Z') && (runeValue < '0' || runeValue > '9') && runeValue != '_' && runeValue != '-' {
			return tomlQuote(value)
		}
	}
	return value
}

func tomlQuote(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, runeValue := range strings.ToValidUTF8(value, "\uFFFD") {
		switch runeValue {
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			if runeValue < 0x20 || runeValue == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, runeValue)
			} else {
				b.WriteRune(runeValue)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func stringPointer(value string) *string { return &value }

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

func sortedUniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func initCommand(o *options) *cobra.Command {
	var destination, template string
	var nonInteractive, force bool
	command := &cobra.Command{Use: "init", Short: "Create a starter devstrap.toml", RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireMacOS(); err != nil {
			return err
		}
		if template != "" && o.profile != "" && template != o.profile {
			return CodedError{core.ExitInvalid, fmt.Errorf("--profile and --template must identify the same starter profile")}
		}
		if template == "" {
			template = o.profile
		}
		if nonInteractive && template == "" {
			return CodedError{core.ExitInvalid, fmt.Errorf("non-interactive init requires --profile or --template")}
		}
		if _, err := os.Lstat(destination); err == nil && !force {
			return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s (use --force to replace it)", destination)}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		templates := config.Templates()
		if template == "" {
			selected, err := o.prompter.SelectProfile(cmd.InOrStdin(), cmd.OutOrStdout(), templates, promptOptions{Accessible: o.accessible, Color: !o.noColor})
			if err != nil {
				return CodedError{core.ExitCancelled, err}
			}
			template = selected
		}
		for _, item := range templates {
			if item.Name == template {
				if err := writeInitialConfig(destination, []byte(item.TOML), force); err != nil {
					if errors.Is(err, os.ErrExist) {
						return CodedError{core.ExitInvalid, fmt.Errorf("refusing to overwrite %s (use --force to replace it)", destination)}
					}
					return err
				}
				if o.quiet && !o.json {
					return nil
				}
				_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), destination)
				return writeErr
			}
		}
		return CodedError{core.ExitInvalid, fmt.Errorf("unknown template %q", template)}
	}}
	command.Flags().StringVarP(&destination, "output", "o", "devstrap.toml", "starter configuration path")
	command.Flags().StringVar(&template, "template", "", "template name")
	command.Flags().BoolVar(&nonInteractive, "non-interactive", false, "require an explicit starter profile")
	command.Flags().BoolVarP(&force, "force", "f", false, "replace an existing starter configuration")
	return command
}

func writeInitialConfig(path string, data []byte, force bool) error {
	if !force {
		return writeExport(path, data)
	}
	return os.WriteFile(path, data, 0o600)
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
