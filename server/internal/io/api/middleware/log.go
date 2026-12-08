package middleware

import (
	"log/slog"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

func LogMW() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) error {
			start := time.Now()
			err := next(ectx)

			ctx := ectx.Request().Context()
			attrs := []any{
				slog.String("method", ectx.Request().Method),
				slog.String("path", ectx.Path()),
				slog.String("request_id", ctxkey.RequestID(ctx)),
				slog.String("client_type", ectx.Request().Header.Get("X-Client-Type")),
				slog.String("client_version", ectx.Request().Header.Get("X-Client-Version")),
				slog.Int("status", ectx.Response().Status),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			}
			if err != nil {
				attrs = append(attrs, slog.String("error", errs.UnwrapFormatted(err)))
				slog.ErrorContext(ctx, "http request", attrs...)
			} else {
				slog.InfoContext(ctx, "http request", attrs...)
			}

			return err
		}
	}
}
