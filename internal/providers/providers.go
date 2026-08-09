// Package providers contains the fixed v0.1 provider set.
package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

type base struct {
	cfg    config.Config
	runner execx.Runner
}

func (b base) command(ctx context.Context, program string, args ...string) (execx.Result, error) {
	return b.runner.Run(ctx, execx.Command{Program: program, Args: args})
}
func unavailable(name, program string, runner execx.Runner, ctx context.Context) core.Diagnostic {
	_, err := runner.Run(ctx, execx.Command{Program: program, Args: []string{"--version"}})
	if err != nil {
		return core.Diagnostic{Provider: name, Severity: "error", Message: fmt.Sprintf("%s is unavailable", program), Remediation: fmt.Sprintf("Install %s, then re-run devstrap.", program)}
	}
	return core.Diagnostic{}
}
func resource(provider, kind, name, value string) core.Resource {
	state := core.StateAbsent
	if value != "" {
		state = core.StatePresent
	}
	return core.Resource{ID: core.ResourceID{Provider: provider, Type: kind, Name: name}, State: state, Value: value}
}
func lines(value string) map[string]bool {
	result := map[string]bool{}
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			result[line] = true
		}
	}
	return result
}
func sorted(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return result
}

type Homebrew struct{ base }

func NewHomebrew(cfg config.Config, runner execx.Runner) *Homebrew {
	return &Homebrew{base{cfg, runner}}
}
func (*Homebrew) Name() string { return "homebrew" }
func (p *Homebrew) Availability(ctx context.Context) core.Diagnostic {
	return unavailable(p.Name(), "brew", p.runner, ctx)
}
func (p *Homebrew) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if diagnostic := p.Availability(ctx); diagnostic.Message != "" {
		return nil, []core.Diagnostic{diagnostic}, nil
	}
	formulae, err := p.command(ctx, "brew", "list", "--formula", "--full-name")
	if err != nil {
		return nil, nil, err
	}
	casks, err := p.command(ctx, "brew", "list", "--cask", "--full-name")
	if err != nil {
		return nil, nil, err
	}
	installedFormulae, installedCasks := lines(formulae.Stdout), lines(casks.Stdout)
	actual := []core.Resource{}
	for _, name := range sorted(p.cfg.Homebrew.Formulae) {
		value := ""
		if installedFormulae[name] {
			value = name
		}
		actual = append(actual, resource(p.Name(), "formula", name, value))
	}
	for _, name := range sorted(p.cfg.Homebrew.Casks) {
		value := ""
		if installedCasks[name] {
			value = name
		}
		actual = append(actual, resource(p.Name(), "cask", name, value))
	}
	return actual, nil, nil
}
func (p *Homebrew) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	desired := map[core.ResourceID]string{}
	for _, name := range p.cfg.Homebrew.Formulae {
		desired[core.ResourceID{Provider: p.Name(), Type: "formula", Name: name}] = name
	}
	for _, name := range p.cfg.Homebrew.Casks {
		desired[core.ResourceID{Provider: p.Name(), Type: "cask", Name: name}] = name
	}
	return changesForDesired(actual, desired), nil, nil
}
func (p *Homebrew) Apply(ctx context.Context, change core.Change) error {
	args := []string{"install"}
	if change.Resource.Type == "cask" {
		args = append(args, "--cask")
	}
	args = append(args, change.Resource.Name)
	_, err := p.runner.Run(ctx, execx.Command{Program: "brew", Args: args, SensitiveArgs: sensitiveArgs(len(args) - 1), Mutation: true})
	return err
}
func (p *Homebrew) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, change.After)
}

type Mise struct{ base }

func NewMise(cfg config.Config, runner execx.Runner) *Mise { return &Mise{base{cfg, runner}} }
func (*Mise) Name() string                                 { return "mise" }
func (p *Mise) Availability(ctx context.Context) core.Diagnostic {
	return unavailable(p.Name(), "mise", p.runner, ctx)
}
func (p *Mise) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if diagnostic := p.Availability(ctx); diagnostic.Message != "" {
		return nil, []core.Diagnostic{diagnostic}, nil
	}
	tools := sorted(mapStringKeys(p.cfg.Mise.Tools))
	if len(tools) == 0 {
		return []core.Resource{}, nil, nil
	}
	installedOutput, err := p.command(ctx, "mise", "ls", "--installed", "--json")
	if err != nil {
		return nil, nil, err
	}
	installed, err := parseMiseTools(installedOutput.Stdout)
	if err != nil {
		return nil, nil, err
	}
	globalOutput, err := p.command(ctx, "mise", "ls", "--global", "--json")
	if err != nil {
		return nil, nil, err
	}
	global, err := parseMiseTools(globalOutput.Stdout)
	if err != nil {
		return nil, nil, err
	}

	actual := make([]core.Resource, 0, len(tools))
	for _, tool := range tools {
		wanted := p.cfg.Mise.Tools[tool]
		value := ""
		resolved, selected := requestedMiseVersion(global[tool], wanted)
		if selected && hasMiseVersion(installed[tool], resolved) {
			value = wanted
		} else {
			value = firstRequestedMiseVersion(global[tool])
			if value == "" || value == wanted {
				value = firstMiseVersion(global[tool])
			}
			if value == "" || value == wanted {
				value = firstMiseVersion(installed[tool])
			}
			if value == wanted {
				value = ""
			}
		}
		actual = append(actual, resource(p.Name(), "tool", tool, value))
	}
	return actual, nil, nil
}
func (p *Mise) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	desired := map[core.ResourceID]string{}
	for name, version := range p.cfg.Mise.Tools {
		desired[core.ResourceID{Provider: p.Name(), Type: "tool", Name: name}] = version
	}
	return changesForDesired(actual, desired), nil, nil
}
func (p *Mise) Apply(ctx context.Context, change core.Change) error {
	wanted := p.cfg.Mise.Tools[change.Resource.Name]
	commands := []struct {
		args      []string
		sensitive map[int]bool
	}{
		{args: []string{"install", change.Resource.Name + "@" + wanted}, sensitive: sensitiveArgs(1)},
		{args: []string{"use", "--global", change.Resource.Name + "@" + wanted}, sensitive: sensitiveArgs(2)},
	}
	for _, command := range commands {
		if _, err := p.runner.Run(ctx, execx.Command{Program: "mise", Args: command.args, SensitiveArgs: command.sensitive, Mutation: true}); err != nil {
			return err
		}
	}
	return nil
}
func (p *Mise) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, change.After)
}

type Git struct{ base }

func NewGit(cfg config.Config, runner execx.Runner) *Git { return &Git{base{cfg, runner}} }
func (*Git) Name() string                                { return "git" }
func (p *Git) Availability(ctx context.Context) core.Diagnostic {
	return unavailable(p.Name(), "git", p.runner, ctx)
}
func (p *Git) desired() map[string]string {
	values := map[string]string{}
	if p.cfg.Git.DefaultBranch != nil {
		values["init.defaultBranch"] = *p.cfg.Git.DefaultBranch
	}
	if p.cfg.Git.AutoCRLF != nil {
		values["core.autocrlf"] = *p.cfg.Git.AutoCRLF
	}
	if p.cfg.Git.PullRebase != nil {
		values["pull.rebase"] = strconv.FormatBool(*p.cfg.Git.PullRebase)
	}
	if p.cfg.Git.UserName != nil {
		values["user.name"] = *p.cfg.Git.UserName
	}
	if p.cfg.Git.UserEmail != nil {
		values["user.email"] = *p.cfg.Git.UserEmail
	}
	if p.cfg.Git.FetchPrune != nil {
		values["fetch.prune"] = strconv.FormatBool(*p.cfg.Git.FetchPrune)
	}
	if p.cfg.Git.ExcludesFile != nil {
		values["core.excludesFile"] = *p.cfg.Git.ExcludesFile
	}
	return values
}
func (p *Git) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if diagnostic := p.Availability(ctx); diagnostic.Message != "" {
		return nil, []core.Diagnostic{diagnostic}, nil
	}
	result := []core.Resource{}
	for _, key := range sorted(mapStringKeys(p.desired())) {
		output, err := p.runner.Run(ctx, execx.Command{Program: "git", Args: []string{"config", "--global", "--get", key}, SensitiveArgs: sensitiveArgs(3)})
		if err != nil {
			if !isAbsent(output) {
				return nil, nil, err
			}
			result = append(result, resource(p.Name(), "setting", key, ""))
			continue
		}
		got := strings.TrimSpace(output.Stdout)
		result = append(result, resource(p.Name(), "setting", key, got))
	}
	return result, nil, nil
}
func (p *Git) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	desired := map[core.ResourceID]string{}
	for name, value := range p.desired() {
		desired[core.ResourceID{Provider: p.Name(), Type: "setting", Name: name}] = value
	}
	changes := changesForDesired(actual, desired)
	for index := range changes {
		changes[index].Sensitive = gitSettingIsSensitive(changes[index].Resource.Name)
	}
	return changes, nil, nil
}
func (p *Git) Apply(ctx context.Context, change core.Change) error {
	_, err := p.runner.Run(ctx, execx.Command{Program: "git", Args: []string{"config", "--global", change.Resource.Name, p.desired()[change.Resource.Name]}, SensitiveArgs: sensitiveArgs(2, 3), Mutation: true})
	return err
}
func (p *Git) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, change.After)
}

func gitSettingIsSensitive(key string) bool {
	switch key {
	case "user.name", "user.email", "core.excludesFile":
		return true
	default:
		return false
	}
}

type GitHub struct{ base }

func NewGitHub(cfg config.Config, runner execx.Runner) *GitHub { return &GitHub{base{cfg, runner}} }
func (*GitHub) Name() string                                   { return "github" }
func (p *GitHub) Availability(ctx context.Context) core.Diagnostic {
	_, err := p.command(ctx, "gh", "auth", "status")
	if err != nil {
		return core.Diagnostic{Provider: p.Name(), Severity: "warning", Message: "GitHub CLI is unavailable or not authenticated", Remediation: "Install gh and run gh auth login yourself."}
	}
	return core.Diagnostic{}
}
func (*GitHub) Detect(context.Context) ([]core.Resource, []core.Diagnostic, error) {
	return nil, nil, nil
}
func (*GitHub) Plan(context.Context, []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	return nil, nil, nil
}
func (*GitHub) Apply(context.Context, core.Change) error  { return nil }
func (*GitHub) Verify(context.Context, core.Change) error { return nil }

type VSCode struct{ base }

func NewVSCode(cfg config.Config, runner execx.Runner) *VSCode { return &VSCode{base{cfg, runner}} }
func (*VSCode) Name() string                                   { return "vscode" }
func (p *VSCode) Availability(ctx context.Context) core.Diagnostic {
	return unavailable(p.Name(), "code", p.runner, ctx)
}
func (p *VSCode) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if diagnostic := p.Availability(ctx); diagnostic.Message != "" {
		return nil, []core.Diagnostic{diagnostic}, nil
	}
	listed, err := p.command(ctx, "code", "--list-extensions")
	if err != nil {
		return nil, nil, err
	}
	installed := lines(listed.Stdout)
	result := []core.Resource{}
	for _, extension := range sorted(p.cfg.VSCode.Extensions) {
		value := ""
		if installed[extension] {
			value = extension
		}
		result = append(result, resource(p.Name(), "extension", extension, value))
	}
	return result, nil, nil
}
func (p *VSCode) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	desired := map[core.ResourceID]string{}
	for _, extension := range p.cfg.VSCode.Extensions {
		desired[core.ResourceID{Provider: p.Name(), Type: "extension", Name: extension}] = extension
	}
	return changesForDesired(actual, desired), nil, nil
}
func (p *VSCode) Apply(ctx context.Context, change core.Change) error {
	_, err := p.runner.Run(ctx, execx.Command{Program: "code", Args: []string{"--install-extension", change.Resource.Name}, SensitiveArgs: sensitiveArgs(1), Mutation: true})
	return err
}
func (p *VSCode) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, change.After)
}

type macSetting struct{ name, domain, key, flag, restart string }

var macSettings = map[string]macSetting{
	"finder_show_all_files": {"finder_show_all_files", "com.apple.finder", "AppleShowAllFiles", "-bool", "Finder"},
	"dock_autohide":         {"dock_autohide", "com.apple.dock", "autohide", "-bool", "Dock"},
	"screenshot_location":   {"screenshot_location", "com.apple.screencapture", "location", "-string", ""},
	"key_repeat":            {"key_repeat", "NSGlobalDomain", "KeyRepeat", "-int", ""},
	"trackpad_tap_to_click": {"trackpad_tap_to_click", "com.apple.AppleMultitouchTrackpad", "Clicking", "-bool", ""},
}

type MacOS struct{ base }

func NewMacOS(cfg config.Config, runner execx.Runner) *MacOS { return &MacOS{base{cfg, runner}} }
func (*MacOS) Name() string                                  { return "macos" }
func (p *MacOS) Availability(ctx context.Context) core.Diagnostic {
	_, err := p.command(ctx, "defaults", "help")
	if err != nil {
		return core.Diagnostic{
			Provider:    p.Name(),
			Severity:    "error",
			Message:     "macOS defaults utility is unavailable",
			Remediation: "Run Devstrap on a supported macOS installation.",
		}
	}
	return core.Diagnostic{}
}
func (p *MacOS) desired() map[string]string {
	values := map[string]string{}
	if p.cfg.MacOS.FinderShowAllFiles != nil {
		values["finder_show_all_files"] = strconv.FormatBool(*p.cfg.MacOS.FinderShowAllFiles)
	}
	if p.cfg.MacOS.DockAutohide != nil {
		values["dock_autohide"] = strconv.FormatBool(*p.cfg.MacOS.DockAutohide)
	}
	if p.cfg.MacOS.ScreenshotLocation != nil {
		values["screenshot_location"] = *p.cfg.MacOS.ScreenshotLocation
	}
	if p.cfg.MacOS.KeyRepeat != nil {
		values["key_repeat"] = strconv.Itoa(*p.cfg.MacOS.KeyRepeat)
	}
	if p.cfg.MacOS.TrackpadTapToClick != nil {
		values["trackpad_tap_to_click"] = strconv.FormatBool(*p.cfg.MacOS.TrackpadTapToClick)
	}
	return values
}
func (p *MacOS) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if diagnostic := p.Availability(ctx); diagnostic.Message != "" {
		return nil, []core.Diagnostic{diagnostic}, nil
	}
	result := []core.Resource{}
	for _, name := range sorted(mapStringKeys(p.desired())) {
		setting := macSettings[name]
		out, err := p.command(ctx, "defaults", "read", setting.domain, setting.key)
		if err != nil {
			if !isAbsent(out) {
				return nil, nil, err
			}
			result = append(result, resource(p.Name(), "setting", name, ""))
			continue
		}
		actual := normalizeDefault(strings.TrimSpace(out.Stdout), setting.flag)
		result = append(result, resource(p.Name(), "setting", name, actual))
	}
	return result, nil, nil
}
func (p *MacOS) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	desired := map[core.ResourceID]string{}
	for name, value := range p.desired() {
		desired[core.ResourceID{Provider: p.Name(), Type: "setting", Name: name}] = value
	}
	return changesForDesired(actual, desired), nil, nil
}
func (p *MacOS) change(name, before, after string) core.Change {
	return core.Change{Resource: core.ResourceID{Provider: p.Name(), Type: "setting", Name: name}, Action: core.ActionUpdate, Before: before, After: after}
}
func (p *MacOS) Apply(ctx context.Context, change core.Change) error {
	setting, ok := macSettings[change.Resource.Name]
	if !ok {
		return fmt.Errorf("unsupported macOS setting %q", change.Resource.Name)
	}
	value := p.desired()[change.Resource.Name]
	if _, err := p.runner.Run(ctx, execx.Command{Program: "defaults", Args: []string{"write", setting.domain, setting.key, setting.flag, value}, SensitiveArgs: sensitiveArgs(4), Mutation: true}); err != nil {
		return err
	}
	if setting.restart != "" {
		_, err := p.runner.Run(ctx, execx.Command{Program: "killall", Args: []string{setting.restart}, Mutation: true})
		return err
	}
	return nil
}
func (p *MacOS) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, change.After)
}

func changesForDesired(actual []core.Resource, desired map[core.ResourceID]string) []core.Change {
	changes := make([]core.Change, 0, len(actual))
	for _, item := range actual {
		action := core.ActionCreate
		after := desired[item.ID]
		if item.State == core.StatePresent {
			if item.Value == after {
				action = core.ActionNoop
			} else {
				action = core.ActionUpdate
			}
		}
		changes = append(changes, core.Change{Resource: item.ID, Action: action, Before: item.Value, After: after})
	}
	return changes
}

func isAbsent(result execx.Result) bool { return result.ExitCode == 1 }

type miseTool struct {
	RequestedVersion string `json:"requested_version"`
	Version          string `json:"version"`
}

func parseMiseTools(value string) (map[string][]miseTool, error) {
	var tools map[string][]miseTool
	if err := json.Unmarshal([]byte(value), &tools); err != nil {
		return nil, fmt.Errorf("parse mise tool state: %w", err)
	}
	return tools, nil
}

func hasMiseVersion(versions []miseTool, wanted string) bool {
	for _, version := range versions {
		if strings.TrimSpace(version.Version) == wanted {
			return true
		}
	}
	return false
}

func requestedMiseVersion(versions []miseTool, wanted string) (string, bool) {
	for _, version := range versions {
		if strings.TrimSpace(version.RequestedVersion) == wanted {
			if resolved := strings.TrimSpace(version.Version); resolved != "" {
				return resolved, true
			}
		}
	}
	return "", false
}

func firstRequestedMiseVersion(versions []miseTool) string {
	for _, version := range versions {
		if value := strings.TrimSpace(version.RequestedVersion); value != "" {
			return value
		}
	}
	return ""
}

func firstMiseVersion(versions []miseTool) string {
	for _, version := range versions {
		if value := strings.TrimSpace(version.Version); value != "" {
			return value
		}
	}
	return ""
}

func sensitiveArgs(positions ...int) map[int]bool {
	values := make(map[int]bool, len(positions))
	for _, position := range positions {
		values[position] = true
	}
	return values
}

func verifyValue(actual []core.Resource, id core.ResourceID, wanted string) error {
	for _, item := range actual {
		if item.ID == id && item.State == core.StatePresent && item.Value == wanted {
			return nil
		}
	}
	return fmt.Errorf("verification failed for %s", id.String())
}
func mapStringKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
func normalizeDefault(value, flag string) string {
	if flag == "-bool" {
		if value == "1" {
			return "true"
		}
		if value == "0" {
			return "false"
		}
	}
	return value
}
