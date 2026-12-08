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
//	@Summary		Принять сообщение по ID
//	@Description	Для request принимается старейшее ожидающее поручение. Операция устанавливает received_at.
//	@Tags			private
//	@Param			X-Session-Key	header	string	true	"Сессия: codex=<session_key> или claude=<UUID>"
//	@Param			message_id		path	string	true	"Message ID"
//	@Success		204
//	@Failure		400,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/messages/{message_id}/take [post]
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
