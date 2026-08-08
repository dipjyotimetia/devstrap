package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestNewJSONLoggerEmitsStructuredSafeFields(t *testing.T) {
	var output bytes.Buffer
	logger, err := New(Options{Level: "debug", Format: "json", Writer: &output})
	if err != nil {
		t.Fatal(err)
	}
	logger.Debug("command_started", "command", "brew install [REDACTED]", "mutation", true)
	line := output.String()
	if !strings.Contains(line, `"msg":"command_started"`) || !strings.Contains(line, `"mutation":true`) {
		t.Fatalf("log = %s", line)
	}
	if strings.Contains(line, "super-secret") {
		t.Fatalf("secret leaked: %s", line)
	}
}

func TestLoggerRoundTripsThroughContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	if got := FromContext(WithLogger(context.Background(), logger)); got != logger {
		t.Fatal("logger was not propagated")
	}
}
