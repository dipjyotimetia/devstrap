package providers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/config"
	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/execx"
)

func TestSSHRequiresAdoptionAndWildcardAcknowledgement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	original := []byte("Host *\n  UseKeychain true\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	provider := testSSHProvider(path, false)
	change := plannedSSHChange(t, provider)
	if !change.Sensitive || change.Action != core.ActionCreate {
		t.Fatalf("change = %#v", change)
	}
	if err := provider.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "--adopt-ssh-config") {
		t.Fatalf("apply without adoption = %v", err)
	}
	assertFileContents(t, path, original)

	provider.AuthorizeAdoption(true, false)
	if err := provider.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "--allow-ssh-wildcard") {
		t.Fatalf("apply without wildcard acknowledgement = %v", err)
	}
	assertFileContents(t, path, original)

	provider.AuthorizeAdoption(true, true)
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), string(original)) || !strings.Contains(string(data), sshManagedBegin) || !strings.Contains(string(data), sshManagedEnd) {
		t.Fatalf("managed SSH config = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, err=%v; want 0600", info.Mode(), err)
	}
	if err := provider.Verify(context.Background(), change); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestSSHDryRunNeverWritesOrRequiresAdoption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	original := []byte("Host *\n  UseKeychain true\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	provider := testSSHProvider(path, true)
	change := plannedSSHChange(t, provider)
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatalf("dry-run Apply() error = %v", err)
	}
	assertFileContents(t, path, original)
}

func TestSSHRejectsMalformedMarkersAndSymlinks(t *testing.T) {
	t.Run("markers", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config")
		if err := os.WriteFile(path, []byte(sshManagedBegin+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		provider := testSSHProvider(path, false)
		actual, _, err := provider.Detect(context.Background())
		if err != nil || len(actual) != 1 || actual[0].State != core.StateError {
			t.Fatalf("Detect() = %#v, %v", actual, err)
		}
		changes, diagnostics, err := provider.Plan(context.Background(), actual)
		if err != nil || len(changes) != 0 || len(diagnostics) != 1 || diagnostics[0].Severity != "error" {
			t.Fatalf("Plan() = %#v, %#v, %v", changes, diagnostics, err)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target")
		path := filepath.Join(dir, "config")
		if err := os.WriteFile(target, []byte("Host *\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		provider := testSSHProvider(path, false)
		actual, _, err := provider.Detect(context.Background())
		if err != nil || len(actual) != 1 || actual[0].State != core.StateError {
			t.Fatalf("Detect() = %#v, %v", actual, err)
		}
	})
	t.Run("symlink parent", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "real-ssh")
		parent := filepath.Join(dir, "ssh")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, parent); err != nil {
			t.Fatal(err)
		}
		provider := testSSHProvider(filepath.Join(parent, "config"), false)
		change := plannedSSHChange(t, provider)
		provider.AuthorizeAdoption(true, true)
		if err := provider.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "real directory") {
			t.Fatalf("Apply() error = %v", err)
		}
	})
}

func TestSSHUpdatesOnlyManagedBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	prefix := "Host other\n  User preserved\n\n"
	oldBlock := sshManagedBegin + "\nHost *\n  UseKeychain false\n" + sshManagedEnd + "\n"
	suffix := "\nHost final\n  Port 22\n"
	if err := os.WriteFile(path, []byte(prefix+oldBlock+suffix), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testSSHProvider(path, false)
	change := plannedSSHChange(t, provider)
	if change.Action != core.ActionUpdate {
		t.Fatalf("change action = %s", change.Action)
	}
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, suffix) || !strings.Contains(text, "UseKeychain true") {
		t.Fatalf("updated configuration = %q", text)
	}
}

func TestSSHRequiresWildcardAcknowledgementWhenUpdatingAnExistingBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	oldBlock := sshManagedBegin + "\nHost example.test\n  User git\n" + sshManagedEnd + "\n"
	if err := os.WriteFile(path, []byte(oldBlock), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := testSSHProvider(path, false)
	change := plannedSSHChange(t, provider)
	if err := provider.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "--allow-ssh-wildcard") {
		t.Fatalf("Apply() error = %v", err)
	}
	provider.AuthorizeAdoption(false, true)
	if err := provider.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
}

func testSSHProvider(path string, dryRun bool) *SSH {
	truth := true
	identity := "~/.ssh/private-identity"
	cfg := config.Config{SSH: config.SSH{Hosts: []config.SSHHost{{Host: "*", IdentityFile: &identity, AddKeysToAgent: &truth, UseKeychain: &truth}}}}
	return NewSSHAt(cfg, execx.SystemFiles{DryRunMode: dryRun}, path)
}

func plannedSSHChange(t *testing.T, provider *SSH) core.Change {
	t.Helper()
	actual, diagnostics, err := provider.Detect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) > 1 {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	changes, diagnostics, err := provider.Plan(context.Background(), actual)
	if err != nil || len(diagnostics) != 0 || len(changes) != 1 {
		t.Fatalf("Plan() = %#v, %#v, %v", changes, diagnostics, err)
	}
	return changes[0]
}

func assertFileContents(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("file = %q, err=%v; want %q", got, err, want)
	}
}
