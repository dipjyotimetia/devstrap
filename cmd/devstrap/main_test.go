package main

import (
	"bytes"
	"context"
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
