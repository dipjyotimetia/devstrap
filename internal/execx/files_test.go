package execx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSystemFilesDryRunDoesNotMutate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	files := SystemFiles{DryRunMode: true}
	if err := files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteAtomic(path, []byte("managed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("dry-run created %q: %v", path, err)
	}
}

func TestSystemFilesWriteAtomicSetsRequestedMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	files := SystemFiles{}
	if err := files.WriteAtomic(path, []byte("managed"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "managed" {
		t.Fatalf("written data = %q, err=%v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}
