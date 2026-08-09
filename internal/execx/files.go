package execx

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// Files is the central filesystem boundary for providers that reconcile typed
// user configuration. Read operations always execute; DryRun suppresses every
// mutation, matching Runner's command behavior.
type Files interface {
	ReadFile(string) ([]byte, error)
	Lstat(string) (os.FileInfo, error)
	MkdirAll(string, os.FileMode) error
	WriteAtomic(string, []byte, os.FileMode) error
	DryRun() bool
}

type SystemFiles struct {
	DryRunMode bool
	Logger     *slog.Logger
}

func (s SystemFiles) ReadFile(path string) ([]byte, error)   { return os.ReadFile(path) }
func (s SystemFiles) Lstat(path string) (os.FileInfo, error) { return os.Lstat(path) }
func (s SystemFiles) DryRun() bool                           { return s.DryRunMode }

func (s SystemFiles) MkdirAll(path string, perm os.FileMode) error {
	if s.DryRunMode {
		s.log("filesystem_simulated")
		return nil
	}
	s.log("filesystem_mkdir")
	return os.MkdirAll(path, perm)
}

func (s SystemFiles) WriteAtomic(path string, data []byte, perm os.FileMode) error {
	if s.DryRunMode {
		s.log("filesystem_simulated")
		return nil
	}
	directory := filepath.Dir(path)
	file, err := os.CreateTemp(directory, ".devstrap-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	temporary := file.Name()
	cleanup := func() { _ = os.Remove(temporary) }
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		cleanup()
		return fmt.Errorf("set temporary file permissions: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		cleanup()
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		cleanup()
		return fmt.Errorf("sync temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		cleanup()
		return fmt.Errorf("replace managed file atomically: %w", err)
	}
	s.log("filesystem_written")
	return nil
}

func (s SystemFiles) log(message string) {
	if s.Logger != nil {
		// Paths can disclose usernames or private workstation layout. Providers
		// already report stable resource IDs, so filesystem logs remain useful
		// without retaining a raw path.
		s.Logger.Debug(message, "mutation", true)
	}
}

// FakeFiles gives provider tests deterministic filesystem behavior without
// touching user configuration.
type FakeFiles struct {
	ReadFileFunc    func(string) ([]byte, error)
	LstatFunc       func(string) (os.FileInfo, error)
	MkdirAllFunc    func(string, os.FileMode) error
	WriteAtomicFunc func(string, []byte, os.FileMode) error
	DryRunMode      bool
	Writes          []string
}

func (f *FakeFiles) ReadFile(path string) ([]byte, error) {
	if f.ReadFileFunc != nil {
		return f.ReadFileFunc(path)
	}
	return nil, os.ErrNotExist
}
func (f *FakeFiles) Lstat(path string) (os.FileInfo, error) {
	if f.LstatFunc != nil {
		return f.LstatFunc(path)
	}
	return nil, os.ErrNotExist
}
func (f *FakeFiles) MkdirAll(path string, perm os.FileMode) error {
	if f.MkdirAllFunc != nil {
		return f.MkdirAllFunc(path, perm)
	}
	return nil
}
func (f *FakeFiles) WriteAtomic(path string, data []byte, perm os.FileMode) error {
	if f.DryRunMode {
		return nil
	}
	f.Writes = append(f.Writes, path)
	if f.WriteAtomicFunc != nil {
		return f.WriteAtomicFunc(path, data, perm)
	}
	return nil
}
func (f *FakeFiles) DryRun() bool { return f.DryRunMode }
