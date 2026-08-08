// Package logging configures and propagates Devstrap's structured logger.
package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

type Options struct {
	Level  string
	Format string
	Writer io.Writer
}

var fallbackLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func New(options Options) (*slog.Logger, error) {
	level := new(slog.LevelVar)
	if err := level.UnmarshalText([]byte(strings.ToUpper(options.Level))); err != nil {
		return nil, fmt.Errorf("invalid log level %q: %w", options.Level, err)
	}
	if options.Writer == nil {
		return nil, fmt.Errorf("log writer is required")
	}
	handlerOptions := &slog.HandlerOptions{Level: level}
	switch options.Format {
	case "json":
		return slog.New(slog.NewJSONHandler(options.Writer, handlerOptions)), nil
	case "text":
		return slog.New(slog.NewTextHandler(options.Writer, handlerOptions)), nil
	default:
		return nil, fmt.Errorf("invalid log format %q (expected json or text)", options.Format)
	}
}

func NewRunID() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "unavailable"
	}
	return hex.EncodeToString(bytes)
}

type contextKey struct{}

func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, logger)
}
func FromContext(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(contextKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return fallbackLogger
}
