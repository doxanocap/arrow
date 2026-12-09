package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
	"github.com/labstack/echo/v4"
)

// PostTake godoc
//
//	@Summary		Take a message by ID
//	@Description	For a request, the oldest waiting request is taken. The operation sets received_at.
//	@Tags			agent
//	@Param			X-Session-Key	header	string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Param			message_id		path	string	true	"Message ID"
//	@Success		204
//	@Failure		400,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/messages/{message_id}/take [post]
//	@Router			/api/v1/user/messages/{message_id}/take [post]
func (c *Controller) PostTake() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		id, err := types.ParseMessageID(ectx.Param("message_id"))
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		err = c.service.Take(ctx, ctxkey.Agent(ctx), id)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.NoContent(http.StatusNoContent)
	}
}
