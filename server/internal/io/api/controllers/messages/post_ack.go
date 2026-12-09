package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// PostAck godoc
//
//	@Summary		Acknowledge a response by its message ID
//	@Description	The author of a request acknowledges a specific response. The first ACK sets ack_at; a repeat keeps the original time.
//	@Tags			agent
//	@Param			X-Session-Key	header	string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Produce		json
//	@Param			message_id	path	string	true	"Response ID"
//	@Success		204
//	@Failure		400,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/messages/{message_id}/ack [post]
//	@Router			/api/v1/user/messages/{message_id}/ack [post]
func (c *Controller) PostAck() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		id, err := types.ParseMessageID(ectx.Param("message_id"))
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		err = c.service.Ack(ctx, ctxkey.Agent(ctx), id)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.NoContent(http.StatusNoContent)
	}
}
