package main

import (
	"context"
	"errors"
	"fmt"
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
		var coded cli.CodedError
		if errors.As(err, &coded) {
			_, _ = fmt.Fprintln(errOut, coded.Err)
		} else {
			_, _ = fmt.Fprintln(errOut, err)
		}
		return cli.ExitCode(err)
	}
	return 0
}
