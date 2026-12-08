package middleware

import (
	"context"
	"crypto/subtle"
	"strings"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

type AgentService interface {
	Get(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error)
}

// AgentContext resolves the caller from X-Session-Key: `codex=<thread>`,
// `claude=<UUID>`, or `owner=<TOKEN>` for the owner's window acting as user.
func AgentContext(service AgentService, ownerToken string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ectx echo.Context) error {
			request := ectx.Request()
			values := request.Header.Values("X-Session-Key")
			if len(values) != 1 {
				return errs.ErrBadRequest()
			}

			filter, err := callerFilter(values[0], ownerToken)
			if err != nil {
				return errs.ErrBadRequest().WithPrivateErrs(err)
			}

			ctx := request.Context()
			agent, err := service.Get(ctx, filter)
			if err != nil {
				return errtrace.Wrap(err)
			}

			ctx = ctxkey.WithAgent(ctx, agent)
			ectx.SetRequest(request.WithContext(ctx))

			return next(ectx)
		}
	}
}

func callerFilter(value, ownerToken string) (dto.AgentFilter, error) {
	name, session, _ := strings.Cut(value, "=")
	name, session = strings.TrimSpace(name), strings.TrimSpace(session)
	if session == "" {
		return dto.AgentFilter{}, errtrace.New("session key is empty")
	}

	if name == "owner" {
		if ownerToken == "" || subtle.ConstantTimeCompare([]byte(session), []byte(ownerToken)) != 1 {
			return dto.AgentFilter{}, errtrace.New("invalid owner token")
		}
		return dto.AgentFilter{Key: new(types.UserAgentKey)}, nil
	}

	harness := types.Harness(name)
	if err := harness.ValidateSession(); err != nil {
		return dto.AgentFilter{}, errtrace.Wrap(err)
	}
	return dto.AgentFilter{Harness: &harness, Session: &session}, nil
}
