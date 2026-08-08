package execx

import (
	"bytes"
	"context"
	"log/slog"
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

func TestRunnerLogsOnlyRedactedCommands(t *testing.T) {
	var output bytes.Buffer
	r := SystemRunner{DryRun: true, Logger: slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	_, err := r.Run(context.Background(), Command{Program: "tool", Args: []string{"--token", "super-secret"}, SensitiveArgs: map[int]bool{1: true}, Mutation: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := output.String(); strings.Contains(got, "super-secret") || !strings.Contains(got, "[REDACTED]") || !strings.Contains(got, "command_simulated") {
		t.Fatalf("unsafe or missing log: %s", got)
	}
}

func TestRunnerDoesNotLogAnExitCodeWhenAProcessCannotStart(t *testing.T) {
	var output bytes.Buffer
	r := SystemRunner{Logger: slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	_, err := r.Run(context.Background(), Command{Program: "definitely-not-installed"})
	if err == nil {
		t.Fatal("expected command start error")
	}
	if got := output.String(); strings.Contains(got, `"exit_code":0`) {
		t.Fatalf("invented exit code: %s", got)
	}
}
