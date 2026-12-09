package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/apps/api"
)

// @title			Arrow API
// @version		0.1
// @description	Local exchange of requests and responses. X-Session-Key identifies the sender session. The time a response is acknowledged is stored in ack_at.
// @BasePath		/
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := api.Run(ctx); err != nil {
		slog.Error("Arrow stopped", "error", errtrace.FormatString(err))
		os.Exit(1)
	}
}
