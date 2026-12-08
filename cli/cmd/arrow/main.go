package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/doxanocap/arrow/cli/internal/app"
)

func main() {
	// Keep a failed stdout write observable after a mutation has been accepted.
	signal.Ignore(syscall.SIGPIPE)

	os.Exit(app.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
