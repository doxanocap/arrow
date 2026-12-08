package middleware

import (
	"github.com/labstack/echo/v4"
	echomiddle "github.com/labstack/echo/v4/middleware"

	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

func RequestIDMW() echo.MiddlewareFunc {
	return echomiddle.RequestIDWithConfig(echomiddle.RequestIDConfig{
		RequestIDHandler: func(ectx echo.Context, id string) {
			request := ectx.Request()
			ctx := ctxkey.WithRequestID(request.Context(), id)
			ectx.SetRequest(request.WithContext(ctx))
		},
	})
}
