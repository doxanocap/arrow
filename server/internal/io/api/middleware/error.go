package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// ErrorMW writes the response and preserves the error for the outer LogMW.
func ErrorMW() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) error {
			if err := next(ectx); err != nil {
				errorHandler(err, ectx)

				return err
			}

			return nil
		}
	}
}

// errorHandler writes the public response; LogMW logs the original error.
func errorHandler(err error, ectx echo.Context) {
	if ectx.Response().Committed {
		return
	}

	ctx := ectx.Request().Context()
	requestID := ctxkey.RequestID(ctx)

	var echoErr *echo.HTTPError
	if errors.As(err, &echoErr) && echoErr != nil {
		if writeErr := ectx.JSON(echoErr.Code, &errs.HTTPError{
			RequestID: requestID,
			Message:   http.StatusText(echoErr.Code),
		}); writeErr != nil {
			slog.ErrorContext(ctx, "http response writer", slog.Any("error", writeErr))
		}
		return
	}

	httpError := &errs.HTTPError{
		RequestID:  requestID,
		StatusCode: http.StatusInternalServerError,
		Message:    "internal error",
	}
	var matched *errs.HTTPError
	if errors.As(err, &matched) && matched != nil {
		httpError = matched.WithRequestID(requestID)
	}

	var writeErr error
	switch httpError.StatusCode {
	case http.StatusNoContent:
		writeErr = ectx.NoContent(httpError.StatusCode)
	default:
		writeErr = ectx.JSON(httpError.StatusCode, httpError)
	}
	if writeErr != nil {
		slog.ErrorContext(ctx, "http response writer", slog.Any("error", writeErr))
	}
}
