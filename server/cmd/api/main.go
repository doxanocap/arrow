package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/app/api"
)

// @title			Arrow API
// @version		0.1
// @description	Локальный обмен поручениями и ответами. X-Session-Key указывает сессию участника. Время подтверждения ответа хранится в ack_at.
// @BasePath		/
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := api.Run(ctx); err != nil {
		slog.Error("Arrow stopped", "error", errtrace.FormatString(err))
		os.Exit(1)
	}
}
