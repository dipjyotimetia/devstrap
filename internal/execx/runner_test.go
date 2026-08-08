package execx

import (
	"context"
	"strings"
	"testing"
)

func TestDryRunSimulatesMutationsButRunsReads(t *testing.T) {
	r := SystemRunner{DryRun: true}
	result, err := r.Run(context.Background(), Command{Program: "definitely-not-installed", Mutation: true})
	if err != nil || !result.Simulated {
		t.Fatalf("mutation result=%+v err=%v", result, err)
	}
	_, err = r.Run(context.Background(), Command{Program: "definitely-not-installed"})
	if err == nil {
		t.Fatal("read command must execute and fail")
	}
}

func TestCommandRedactsSensitiveArguments(t *testing.T) {
	command := Command{Program: "tool", Args: []string{"--token", "secret", "visible"}, SensitiveArgs: map[int]bool{1: true}}
	got := command.String()
	if strings.Contains(got, "secret") || !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("redaction failed: %q", got)
	}
}
