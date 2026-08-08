// Package execx is the only boundary at which Devstrap starts subprocesses.
package execx

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
	Logf   func(string, ...any)
}

func (r SystemRunner) Run(ctx context.Context, command Command) (Result, error) {
	if r.Logf != nil {
		r.Logf("exec %s", command.String())
	}
	if r.DryRun && command.Mutation {
		return Result{Simulated: true}, nil
	}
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
		return result, fmt.Errorf("command %s failed: %w", command.String(), err)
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
