package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

const ownerHeaderName = "owner"

// sessionHeader returns the name and value of X-Session-Key. A missing header
// is 401; several headers or a value without "name=value" are 400.
func sessionHeader(ectx echo.Context) (name, value string, err error) {
	values := ectx.Request().Header.Values("X-Session-Key")
	switch len(values) {
	case 0:
		return "", "", errs.ErrUnauthorized()
	case 1:
	default:
		return "", "", errs.ErrBadRequest()
	}
	name, value, _ = strings.Cut(values[0], "=")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	if name == "" || value == "" {
		return "", "", errs.ErrBadRequest()
	}
	return name, value, nil
}

// AgentSessionOnly admits only agent sessions (codex=<key>, claude=<UUID>). It
// does not look the session up: registration needs a session that is not in the
// registry yet. The owner key is refused with 403.
func AgentSessionOnly() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) error {
			name, _, err := sessionHeader(ectx)
			if err != nil {
				return err
			}
			if name == ownerHeaderName {
				return errs.ErrForbidden()
			}
			if err := types.Harness(name).ValidateSession(); err != nil {
				return errs.ErrBadRequest().WithPrivateErrs(err)
			}
			return next(ectx)
		}
	}
}

// OwnerOnly admits only the owner's window (owner=<TOKEN>). Anything else,
// including an agent session or a wrong token, is 403.
func OwnerOnly(ownerToken string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) error {
			name, token, err := sessionHeader(ectx)
			if err != nil {
				return err
			}
			if name != ownerHeaderName || ownerToken == "" ||
				subtle.ConstantTimeCompare([]byte(token), []byte(ownerToken)) != 1 {
				return errs.ErrForbidden()
			}
			return next(ectx)
		}
	}
}
