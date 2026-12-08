package middleware

import (
	"net/http"
	"runtime"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"
)

// RecoverMW returns a safe error through ErrorMW and LogMW without logging the
// panic value, which may contain credentials or a request payload.
func RecoverMW() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) (err error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					if recovered == http.ErrAbortHandler {
						panic(recovered)
					}

					var pcs [32]uintptr
					count := runtime.Callers(2, pcs[:])
					err = errtrace.New("http handler panic")
					for i := count - 1; i >= 0; i-- {
						err = &panicFrame{
							pc: pcs[i],
							cause: err,
						}
					}
				}
			}()

			return next(ectx)
		}
	}
}

// panicFrame implements errtrace's frame protocol without retaining panic data.
type panicFrame struct {
	pc uintptr
	cause error
}

func (e *panicFrame) Error() string {
	return "http handler panic"
}

func (e *panicFrame) Unwrap() error {
	return e.cause
}

func (e *panicFrame) TracePC() uintptr {
	return e.pc
}
