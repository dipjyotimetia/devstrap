package providers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

const (
	sshManagedBegin = "# >>> devstrap managed ssh config >>>"
	sshManagedEnd   = "# <<< devstrap managed ssh config <<<"
)

// SSH manages a narrow typed OpenSSH block without taking ownership of the
// rest of the user's ~/.ssh/config file.
type SSH struct {
	cfg                  config.SSH
	files                execx.Files
	path                 string
	adoptExistingConfig  bool
	allowWildcardOnAdopt bool
}

func NewSSH(cfg config.Config, files execx.Files) *SSH {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return NewSSHAt(cfg, files, filepath.Join(home, ".ssh", "config"))
}

// NewSSHAt is provided for deterministic tests; production code uses NewSSH.
func NewSSHAt(cfg config.Config, files execx.Files, path string) *SSH {
	return &SSH{cfg: cfg.SSH, files: files, path: path}
}

func (*SSH) Name() string                                 { return "ssh" }
func (*SSH) Availability(context.Context) core.Diagnostic { return core.Diagnostic{} }

// AuthorizeAdoption records the explicit command-line consent required before
// extending an existing unmanaged SSH configuration.
func (p *SSH) AuthorizeAdoption(adopt, allowWildcard bool) {
	p.adoptExistingConfig = adopt
	p.allowWildcardOnAdopt = allowWildcard
}

func (p *SSH) Detect(context.Context) ([]core.Resource, []core.Diagnostic, error) {
	if len(p.cfg.Hosts) == 0 {
		_, diagnostics, err := p.readConfig()
		return nil, diagnostics, err
	}
	state, diagnostics, err := p.readConfig()
	if err != nil {
		return []core.Resource{{ID: p.resourceID(), State: core.StateError}}, diagnostics, nil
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

func (p *SSH) Plan(_ context.Context, actual []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	if len(p.cfg.Hosts) == 0 {
		return nil, nil, nil
	}
	if len(actual) != 1 || actual[0].State == core.StateError {
		return nil, []core.Diagnostic{{Provider: p.Name(), Severity: "error", Message: "SSH configuration cannot be safely inspected", Remediation: "Repair the SSH configuration manually before rerunning Devstrap."}}, nil
	}
	change := core.Change{Resource: p.resourceID(), Before: actual[0].Value, After: "managed", Sensitive: true}
	if actual[0].State == core.StatePresent && actual[0].Value == "managed" {
		change.Action = core.ActionNoop
	} else if actual[0].State == core.StatePresent {
		change.Action = core.ActionUpdate
		change.Message = "update Devstrap-managed SSH block"
	} else {
		change.Action = core.ActionCreate
		change.Message = "create Devstrap-managed SSH block"
	}
	return []core.Change{change}, nil, nil
}

func (p *SSH) Apply(_ context.Context, change core.Change) error {
	if change.Resource != p.resourceID() {
		return fmt.Errorf("unsupported SSH resource %s", change.Resource.String())
	}
	state, _, err := p.readConfig()
	if err != nil {
		return err
	}
	if p.files.DryRun() {
		return nil
	}
	if !state.hasBlock {
		if state.exists && !p.adoptExistingConfig {
			return errors.New("refusing to modify unmanaged SSH configuration; rerun with --adopt-ssh-config after reviewing the plan")
		}
	}
	if p.hasWildcard() && !state.hasWildcard && !p.allowWildcardOnAdopt {
		return errors.New("refusing to create Host * SSH policy; rerun with --allow-ssh-wildcard after reviewing the plan")
	}
	parent := filepath.Dir(p.path)
	if info, err := p.files.Lstat(parent); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("SSH configuration directory must be a real directory, not a symlink")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect SSH configuration directory: %w", err)
	}
	if err := p.files.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create SSH configuration directory: %w", err)
	}
	return p.files.WriteAtomic(p.path, renderSSHConfig(state, p.cfg.Hosts), 0o600)
}

func (p *SSH) Verify(ctx context.Context, change core.Change) error {
	actual, _, err := p.Detect(ctx)
	if err != nil {
		return err
	}
	return verifyValue(actual, change.Resource, "managed")
}

func (p *SSH) resourceID() core.ResourceID {
	return core.ResourceID{Provider: p.Name(), Type: "config", Name: "managed"}
}

func (p *SSH) hasWildcard() bool {
	for _, host := range p.cfg.Hosts {
		if host.Host == "*" {
			return true
		}
	}
	return false
}

type sshConfigState struct {
	exists         bool
	hasBlock       bool
	hasWildcard    bool
	matchesDesired bool
	prefix         []byte
	suffix         []byte
}

func (p *SSH) readConfig() (sshConfigState, []core.Diagnostic, error) {
	info, err := p.files.Lstat(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return sshConfigState{}, nil, nil
	}
	if err != nil {
		return sshConfigState{}, nil, fmt.Errorf("inspect SSH configuration: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return sshConfigState{}, nil, errors.New("SSH configuration must be a regular file, not a symlink")
	}
	diagnostics := []core.Diagnostic{}
	if info.Mode().Perm()&0o077 != 0 {
		diagnostics = append(diagnostics, core.Diagnostic{Provider: p.Name(), Severity: "warning", Message: "SSH configuration permissions are broader than 0600", Remediation: "Run devstrap apply after explicitly adopting a managed SSH block, or set ~/.ssh/config to mode 0600 yourself."})
	}
	data, err := p.files.ReadFile(p.path)
	if err != nil {
		return sshConfigState{}, diagnostics, fmt.Errorf("read SSH configuration: %w", err)
	}
	prefix, block, suffix, hasBlock, err := splitSSHManagedBlock(data)
	if err != nil {
		return sshConfigState{}, diagnostics, err
	}
	state := sshConfigState{exists: true, hasBlock: hasBlock, prefix: prefix, suffix: suffix}
	if hasBlock {
		state.hasWildcard = bytes.Contains(normalizeLines(block), []byte("\nHost *\n"))
		state.matchesDesired = bytes.Equal(normalizeLines(block), normalizeLines(renderSSHBlock(p.cfg.Hosts)))
	}
	return state, diagnostics, nil
}

func splitSSHManagedBlock(data []byte) (prefix, block, suffix []byte, hasBlock bool, err error) {
	begin := bytes.Index(data, []byte(sshManagedBegin))
	end := bytes.Index(data, []byte(sshManagedEnd))
	if begin < 0 && end < 0 {
		return data, nil, nil, false, nil
	}
	if begin < 0 || end < 0 || end < begin || bytes.Count(data, []byte(sshManagedBegin)) != 1 || bytes.Count(data, []byte(sshManagedEnd)) != 1 {
		return nil, nil, nil, false, errors.New("SSH configuration has malformed Devstrap managed-block markers")
	}
	endLine := end + len(sshManagedEnd)
	if endLine < len(data) && data[endLine] == '\n' {
		endLine++
	}
	return data[:begin], data[begin:endLine], data[endLine:], true, nil
}

func renderSSHConfig(state sshConfigState, hosts []config.SSHHost) []byte {
	block := renderSSHBlock(hosts)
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

func renderSSHBlock(hosts []config.SSHHost) []byte {
	ordered := append([]config.SSHHost(nil), hosts...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Host < ordered[j].Host })
	var rendered strings.Builder
	rendered.WriteString(sshManagedBegin)
	rendered.WriteByte('\n')
	for _, host := range ordered {
		rendered.WriteString("Host ")
		rendered.WriteString(host.Host)
		rendered.WriteByte('\n')
		writeSSHString(&rendered, "Hostname", host.Hostname)
		writeSSHString(&rendered, "User", host.User)
		if host.Port != nil {
			fmt.Fprintf(&rendered, "  Port %d\n", *host.Port)
		}
		writeSSHString(&rendered, "IdentityFile", host.IdentityFile)
		writeSSHBool(&rendered, "IdentitiesOnly", host.IdentitiesOnly)
		writeSSHBool(&rendered, "AddKeysToAgent", host.AddKeysToAgent)
		writeSSHBool(&rendered, "UseKeychain", host.UseKeychain)
	}
	rendered.WriteString(sshManagedEnd)
	rendered.WriteByte('\n')
	return []byte(rendered.String())
}

func writeSSHString(rendered *strings.Builder, key string, value *string) {
	if value != nil {
		fmt.Fprintf(rendered, "  %s %s\n", key, *value)
	}
}
func writeSSHBool(rendered *strings.Builder, key string, value *bool) {
	if value != nil {
		fmt.Fprintf(rendered, "  %s %s\n", key, strconv.FormatBool(*value))
	}
}

func normalizeLines(data []byte) []byte { return bytes.TrimSpace(data) }
