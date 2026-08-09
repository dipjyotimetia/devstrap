package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dipjyotimetia/devstrap/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root := cli.NewRoot(os.Stdin, os.Stdout, os.Stderr)
	root.SetContext(ctx)
	if err := root.Execute(); err != nil {
		var coded cli.CodedError
		if errors.As(err, &coded) {
			fmt.Fprintln(os.Stderr, coded.Err)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(cli.ExitCode(err))
	}
}
