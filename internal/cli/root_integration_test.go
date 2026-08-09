package cli

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/engine"
)

func TestCLIPlanDiffDoctorAndDryRunApplyUseInjectedProviderSet(t *testing.T) {
	previousGOOS := currentGOOS
	currentGOOS = "darwin"
	t.Cleanup(func() { currentGOOS = previousGOOS })
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (string, *cliTestProvider, error) {
		var stdout, stderr bytes.Buffer
		provider := &cliTestProvider{}
		root := newRoot(bytes.NewReader(nil), &stdout, &stderr, &options{parallelism: 1, providerFactory: func(config.Config, bool, *slog.Logger) ([]engine.Provider, map[string]engine.Provider) {
			return []engine.Provider{provider}, map[string]engine.Provider{"test": provider}
		}})
		root.SetArgs(append([]string{"--config", configPath}, args...))
		err := root.Execute()
		return stdout.String(), provider, err
	}

	output, _, err := run("plan", "--json")
	if err != nil || !strings.Contains(output, `"schema_version": 1`) {
		t.Fatalf("plan output=%q err=%v", output, err)
	}
	_, _, err = run("diff")
	if ExitCode(err) != int(core.ExitChanges) {
		t.Fatalf("diff err=%v code=%d", err, ExitCode(err))
	}
	output, _, err = run("status", "--json")
	if err != nil || !strings.Contains(output, `"managed_resources": 1`) || !strings.Contains(output, `"status": "warning"`) {
		t.Fatalf("status output=%q err=%v", output, err)
	}
	output, _, err = run("doctor", "--provider", "test")
	if err != nil || !strings.Contains(output, "warning") {
		t.Fatalf("doctor output=%q err=%v", output, err)
	}
	output, provider, err := run("apply", "--dry-run")
	if err != nil || !provider.applied || !strings.Contains(output, "Applied 1 change") {
		t.Fatalf("apply output=%q applied=%t err=%v", output, provider.applied, err)
	}
}

func TestApplySSHAdoptionFlagsGateWildcardWrites(t *testing.T) {
	setTestDarwin(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	configPath := filepath.Join(t.TempDir(), "devstrap.toml")
	if err := os.WriteFile(configPath, []byte(`version = 1
[[ssh.hosts]]
host = "*"
identity_file = "~/.ssh/id_ed25519"
add_keys_to_agent = true
use_keychain = true
`), 0o600); err != nil {
		t.Fatal(err)
	}
	sshPath := filepath.Join(home, ".ssh", "config")
	if err := os.MkdirAll(filepath.Dir(sshPath), 0o700); err != nil {
		t.Fatal(err)
	}
	original := []byte("Host *\n  UseKeychain true\n")
	if err := os.WriteFile(sshPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		root := NewRoot(bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{})
		root.SetArgs(append([]string{"--config", configPath, "apply", "--target", "ssh", "--yes"}, args...))
		return root.Execute()
	}
	if err := run(); ExitCode(err) != int(core.ExitApplyFailed) || !strings.Contains(err.Error(), "--adopt-ssh-config") {
		t.Fatalf("unadopted apply error = %v", err)
	}
	if err := run("--adopt-ssh-config"); ExitCode(err) != int(core.ExitApplyFailed) || !strings.Contains(err.Error(), "--allow-ssh-wildcard") {
		t.Fatalf("wildcard apply error = %v", err)
	}
	if err := run("--adopt-ssh-config", "--allow-ssh-wildcard"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(sshPath)
	if err != nil || !strings.Contains(string(data), "devstrap managed ssh config") {
		t.Fatalf("managed config = %q, err=%v", data, err)
	}
}

type cliTestProvider struct{ applied bool }

func (*cliTestProvider) Name() string { return "test" }
func (*cliTestProvider) Availability(context.Context) core.Diagnostic {
	return core.Diagnostic{Provider: "test", Severity: "warning", Message: "fixture warning"}
}
func (*cliTestProvider) Detect(context.Context) ([]core.Resource, []core.Diagnostic, error) {
	return []core.Resource{{ID: core.ResourceID{Provider: "test", Type: "resource", Name: "sample"}, State: core.StateAbsent}}, nil, nil
}
func (*cliTestProvider) Plan(context.Context, []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	return []core.Change{{Resource: core.ResourceID{Provider: "test", Type: "resource", Name: "sample"}, Action: core.ActionCreate, After: "configured"}}, nil, nil
}
func (p *cliTestProvider) Apply(context.Context, core.Change) error { p.applied = true; return nil }
func (*cliTestProvider) Verify(context.Context, core.Change) error  { return nil }
