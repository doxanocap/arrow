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
//	@Summary		Подтвердить ответ по ID сообщения response
//	@Description	Автор request подтверждает конкретный response. Первый ACK фиксирует ack_at. Повтор сохраняет исходное время.
//	@Tags			private
//	@Param			X-Session-Key	header	string	true	"Сессия: codex=<session_key> или claude=<UUID>"
//	@Produce		json
//	@Param			message_id	path	string	true	"ID ответа"
//	@Success		204
//	@Failure		400,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/messages/{message_id}/ack [post]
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
