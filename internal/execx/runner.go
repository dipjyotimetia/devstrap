// Package execx is the only boundary at which Devstrap starts subprocesses.
package execx

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Command struct {
	Program       string
	Args          []string
	Dir           string
	Env           map[string]string
	SensitiveArgs map[int]bool
	Mutation      bool
}

func (c Command) String() string {
	parts := append([]string{c.Program}, c.Args...)
	for i := range c.Args {
		if c.SensitiveArgs[i] {
			parts[i+1] = "[REDACTED]"
		}
	}
	return strings.Join(parts, " ")
}

type Result struct {
	Stdout, Stderr string
	ExitCode       int
	Simulated      bool
}
type Runner interface {
	Run(context.Context, Command) (Result, error)
}
type SystemRunner struct {
	DryRun bool
	Logger *slog.Logger
}

func (r SystemRunner) Run(ctx context.Context, command Command) (Result, error) {
	if r.Logger != nil {
		r.Logger.Debug("command_started", "command", command.String(), "mutation", command.Mutation)
	}
	if r.DryRun && command.Mutation {
		if r.Logger != nil {
			r.Logger.Debug("command_simulated", "command", command.String(), "mutation", true)
		}
		return Result{Simulated: true}, nil
	}
	started := time.Now()
	cmd := exec.CommandContext(ctx, command.Program, command.Args...)
	cmd.Dir = command.Dir
	if len(command.Env) > 0 {
		env := os.Environ()
		for key, value := range command.Env {
			env = append(env, key+"="+value)
		}
		cmd.Env = env
	}
	output, err := cmd.Output()
	result := Result{Stdout: string(output)}
	if exit, ok := err.(*exec.ExitError); ok {
		result.Stderr = string(exit.Stderr)
		result.ExitCode = exit.ExitCode()
	}
	if err != nil {
		if r.Logger != nil {
			attributes := []slog.Attr{slog.String("command", command.String()), slog.Bool("mutation", command.Mutation), slog.Int64("duration_ms", time.Since(started).Milliseconds())}
			if result.ExitCode != 0 {
				attributes = append(attributes, slog.Int("exit_code", result.ExitCode))
			}
			r.Logger.LogAttrs(ctx, slog.LevelWarn, "command_failed", attributes...)
		}
		return result, fmt.Errorf("command %s failed: %w", command.String(), err)
	}
	if r.Logger != nil {
		r.Logger.Debug("command_finished", "command", command.String(), "mutation", command.Mutation, "duration_ms", time.Since(started).Milliseconds())
	}
	return result, nil
}

type FakeRunner struct {
	Commands []Command
	RunFunc  func(context.Context, Command) (Result, error)
}

func (r *FakeRunner) Run(ctx context.Context, command Command) (Result, error) {
	r.Commands = append(r.Commands, command)
	if r.RunFunc != nil {
		return r.RunFunc(ctx, command)
	}
	return Result{}, nil
}
