package providers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

const (
	zshManagedBegin = "# >>> devstrap managed zsh config >>>"
	zshManagedEnd   = "# <<< devstrap managed zsh config <<<"
)

// Zsh manages only Devstrap's explicit block in a .zshrc file. The surrounding
// configuration remains opaque and is preserved byte-for-byte.
type Zsh struct {
	cfg           config.Zsh
	files         execx.Files
	runner        execx.Runner
	path          string
	adoptExisting bool
}

func NewZsh(cfg config.Config, files execx.Files, runner execx.Runner) *Zsh {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return NewZshAt(cfg, files, runner, filepath.Join(home, ".zshrc"))
}

// NewZshAt is provided for deterministic tests; production code uses NewZsh.
func NewZshAt(cfg config.Config, files execx.Files, runner execx.Runner, path string) *Zsh {
	return &Zsh{cfg: cfg.Shell.Zsh, files: files, runner: runner, path: path}
}

func (*Zsh) Name() string                                 { return "zsh" }
func (*Zsh) Availability(context.Context) core.Diagnostic { return core.Diagnostic{} }

// AuthorizeAdoption records the explicit command-line consent required before
// adding a Devstrap block to an existing handwritten Zsh configuration.
func (p *Zsh) AuthorizeAdoption(adopt bool) { p.adoptExisting = adopt }

func (p *Zsh) Detect(ctx context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if len(p.cfg.Path) == 0 && len(p.cfg.Integrations) == 0 {
		return nil, nil, nil
	}
	state, diagnostics, err := p.readConfig()
	if err != nil {
		return []core.Resource{{ID: p.resourceID(), State: core.StateError}}, diagnostics, nil
	}
	diagnostics = append(diagnostics, p.integrationDiagnostics(ctx)...)
	unmanagedDiagnostics, runtimeConflict := p.unmanagedDiagnostics(state)
	diagnostics = append(diagnostics, unmanagedDiagnostics...)
	if runtimeConflict {
		return []core.Resource{{ID: p.resourceID(), State: core.StateError, Value: "runtime-conflict"}}, diagnostics, nil
	}
	value := ""
	resourceState := core.StateAbsent
	if state.hasBlock {
		resourceState = core.StatePresent
		if state.matchesDesired {
			value = "managed"
		} else {
			value = "drifted"
		}
	}
	return []core.Resource{{ID: p.resourceID(), State: resourceState, Value: value}}, diagnostics, nil
}

func (p *Zsh) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	if len(p.cfg.Path) == 0 && len(p.cfg.Integrations) == 0 {
		return nil, nil, nil
	}
	if len(actual) != 1 || actual[0].State == core.StateError {
		if len(actual) == 1 && actual[0].Value == "runtime-conflict" {
			return nil, []core.Diagnostic{{Provider: p.Name(), Severity: "error", Message: "unmanaged runtime activation conflicts with declared mise Zsh integration", Remediation: "Retire the competing runtime activation from outside the Devstrap block, then rerun devstrap."}}, nil
		}
		return nil, []core.Diagnostic{{Provider: p.Name(), Severity: "error", Message: "Zsh configuration cannot be safely inspected", Remediation: "Repair the Zsh configuration manually before rerunning Devstrap."}}, nil
	}
	change := core.Change{Resource: p.resourceID(), Before: actual[0].Value, After: "managed", Sensitive: true}
	if actual[0].State == core.StatePresent && actual[0].Value == "managed" {
		change.Action = core.ActionNoop
	} else if actual[0].State == core.StatePresent {
		change.Action = core.ActionUpdate
		change.Message = "update Devstrap-managed Zsh block"
	} else {
		change.Action = core.ActionCreate
		change.Message = "create Devstrap-managed Zsh block"
	}
	return []core.Change{change}, nil, nil
}

func (p *Zsh) Apply(_ context.Context, change core.Change) error {
	if change.Resource != p.resourceID() {
		return fmt.Errorf("unsupported Zsh resource %s", change.Resource.String())
	}
	state, _, err := p.readConfig()
	if err != nil {
		return err
	}
	if p.files.DryRun() {
		return nil
	}
	if !state.hasBlock && state.exists && !p.adoptExisting {
		return errors.New("refusing to modify unmanaged Zsh configuration; rerun with --adopt-zsh-config after reviewing the plan")
	}
	parent := filepath.Dir(p.path)
	if info, err := p.files.Lstat(parent); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("Zsh configuration directory must be a real directory, not a symlink")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect Zsh configuration directory: %w", err)
	}
	if err := p.files.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create Zsh configuration directory: %w", err)
	}
	return p.files.WriteAtomic(p.path, renderZshConfig(state, p.cfg), 0o600)
}

func (p *Zsh) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, "managed")
}

func (p *Zsh) resourceID() core.ResourceID {
	return core.ResourceID{Provider: p.Name(), Type: "config", Name: "managed"}
}

func (p *Zsh) integrationDiagnostics(ctx context.Context) []core.Diagnostic {
	diagnostics := []core.Diagnostic{}
	for _, integration := range zshIntegrationOrder {
		if !contains(p.cfg.Integrations, integration.name) || integration.name == "completion" {
			continue
		}
		if _, err := p.runner.Run(ctx, execx.Command{Program: integration.program, Args: integration.args}); err != nil {
			diagnostics = append(diagnostics, core.Diagnostic{Provider: p.Name(), Severity: "warning", Message: fmt.Sprintf("declared Zsh integration %q is unavailable", integration.name), Remediation: fmt.Sprintf("Install %s through declared Homebrew packages, then rerun devstrap.", integration.program)})
		}
	}
	return diagnostics
}

func (p *Zsh) unmanagedDiagnostics(state zshConfigState) ([]core.Diagnostic, bool) {
	unmanaged := string(append(append([]byte(nil), state.prefix...), state.suffix...))
	diagnostics := []core.Diagnostic{}
	runtimeConflict := false
	if contains(p.cfg.Integrations, "mise") {
		for _, runtime := range []struct {
			name, marker string
			blocks       bool
		}{
			{name: "fnm", marker: "fnm env", blocks: true},
			{name: "asdf", marker: "asdf.sh", blocks: true},
			{name: "SDKMAN", marker: "sdkman-init.sh"},
		} {
			if strings.Contains(unmanaged, runtime.marker) {
				remediation := fmt.Sprintf("Review the %s activation outside the Devstrap block before enabling mise.", runtime.name)
				if runtime.blocks {
					remediation = fmt.Sprintf("Retire the %s activation outside the Devstrap block before enabling mise.", runtime.name)
				}
				diagnostics = append(diagnostics, core.Diagnostic{Provider: p.Name(), Severity: "warning", Message: fmt.Sprintf("unmanaged %s activation may conflict with declared mise integration", runtime.name), Remediation: remediation})
				runtimeConflict = runtimeConflict || runtime.blocks
			}
		}
	}
	for _, marker := range []string{"--dangerously-skip-permissions", "git commit --amend", "git branch -D", "git reset --hard", "rm -rf", "docker container prune", "docker image prune", "docker volume prune"} {
		if strings.Contains(unmanaged, marker) {
			diagnostics = append(diagnostics, core.Diagnostic{Provider: p.Name(), Severity: "warning", Message: "unmanaged Zsh aliases include potentially destructive commands", Remediation: "Review those aliases manually; Devstrap leaves them unchanged."})
			break
		}
	}
	return diagnostics, runtimeConflict
}

type zshConfigState struct {
	exists         bool
	hasBlock       bool
	matchesDesired bool
	prefix         []byte
	suffix         []byte
}

func (p *Zsh) readConfig() (zshConfigState, []core.Diagnostic, error) {
	info, err := p.files.Lstat(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return zshConfigState{}, nil, nil
	}
	if err != nil {
		return zshConfigState{}, nil, fmt.Errorf("inspect Zsh configuration: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return zshConfigState{}, nil, errors.New("Zsh configuration must be a regular file, not a symlink")
	}
	data, err := p.files.ReadFile(p.path)
	if err != nil {
		return zshConfigState{}, nil, fmt.Errorf("read Zsh configuration: %w", err)
	}
	prefix, block, suffix, hasBlock, err := splitZshManagedBlock(data)
	if err != nil {
		return zshConfigState{}, nil, err
	}
	state := zshConfigState{exists: true, hasBlock: hasBlock, prefix: prefix, suffix: suffix}
	if hasBlock {
		state.matchesDesired = bytes.Equal(normalizeLines(block), normalizeLines(renderZshBlock(p.cfg)))
	}
	return state, nil, nil
}

func splitZshManagedBlock(data []byte) (prefix, block, suffix []byte, hasBlock bool, err error) {
	begin := bytes.Index(data, []byte(zshManagedBegin))
	end := bytes.Index(data, []byte(zshManagedEnd))
	if begin < 0 && end < 0 {
		return data, nil, nil, false, nil
	}
	if begin < 0 || end < 0 || end < begin || bytes.Count(data, []byte(zshManagedBegin)) != 1 || bytes.Count(data, []byte(zshManagedEnd)) != 1 {
		return nil, nil, nil, false, errors.New("Zsh configuration has malformed Devstrap managed-block markers")
	}
	endLine := end + len(zshManagedEnd)
	if endLine < len(data) && data[endLine] == '\n' {
		endLine++
	}
	return data[:begin], data[begin:endLine], data[endLine:], true, nil
}

func renderZshConfig(state zshConfigState, cfg config.Zsh) []byte {
	block := renderZshBlock(cfg)
	if state.hasBlock {
		return append(append(append([]byte(nil), state.prefix...), block...), state.suffix...)
	}
	data := append([]byte(nil), state.prefix...)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n\n")) {
		data = append(data, '\n')
	}
	return append(data, block...)
}

type zshIntegration struct {
	name    string
	program string
	args    []string
	render  string
}

var zshIntegrationOrder = []zshIntegration{
	{name: "mise", program: "mise", args: []string{"--version"}, render: "if (( $+commands[mise] )); then\n  eval \"$(mise activate zsh)\"\nfi\n"},
	{name: "fzf", program: "fzf", args: []string{"--version"}, render: "if (( $+commands[fzf] )); then\n  source <(fzf --zsh)\nfi\n"},
	{name: "direnv", program: "direnv", args: []string{"version"}, render: "if (( $+commands[direnv] )); then\n  eval \"$(direnv hook zsh)\"\nfi\n"},
	{name: "zoxide", program: "zoxide", args: []string{"--version"}, render: "if (( $+commands[zoxide] )); then\n  eval \"$(zoxide init zsh)\"\nfi\n"},
	{name: "completion", render: "autoload -Uz compinit\ncompinit -d \"${XDG_CACHE_HOME:-$HOME/.cache}/zsh/zcompdump\"\n"},
}

func renderZshBlock(cfg config.Zsh) []byte {
	var rendered strings.Builder
	rendered.WriteString(zshManagedBegin)
	rendered.WriteString("\n# This block is managed by Devstrap. Keep custom shell configuration outside it.\n")
	if len(cfg.Path) > 0 {
		rendered.WriteString("typeset -U path\npath=(\n")
		for _, entry := range cfg.Path {
			fmt.Fprintf(&rendered, "  \"%s\"\n", entry)
		}
		rendered.WriteString("  $path\n)\n")
	}
	for _, integration := range zshIntegrationOrder {
		if contains(cfg.Integrations, integration.name) {
			rendered.WriteString(integration.render)
		}
	}
	rendered.WriteString(zshManagedEnd)
	rendered.WriteByte('\n')
	return []byte(rendered.String())
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
