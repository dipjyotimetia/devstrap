package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPrintsVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"version"}, bytes.NewReader(nil), &stdout, &stderr); code != 0 {
		t.Fatalf("run() exit code = %d, stderr=%q", code, stderr.String())
	}
	if stdout.String() != "dev\n" {
		t.Fatalf("version output = %q", stdout.String())
	}
}

func TestRunWritesCodedErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing.toml")
	if code := run(context.Background(), []string{"--config", missing, "validate"}, bytes.NewReader(nil), &stdout, &stderr); code != 2 {
		t.Fatalf("run() exit code = %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "config") {
		t.Fatalf("error output = %q", stderr.String())
	}
}
