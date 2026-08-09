package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/dipjyotimetia/devstrap/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	root := cli.NewRoot(in, out, errOut)
	root.SetArgs(args)
	root.SetContext(ctx)
	if err := root.Execute(); err != nil {
		return cli.ExitCode(err)
	}
	return 0
}
