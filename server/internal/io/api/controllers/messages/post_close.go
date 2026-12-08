package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// PostClose godoc
//
//	@Summary		Закрыть сообщение без ответа
//	@Description	Только владелец (owner=<TOKEN>). Ставит responded_at без response_id: поручение больше не блокирует получателя. Уже отвеченное или закрытое даёт 409.
//	@Tags			private
//	@Param			X-Session-Key	header	string	true	"owner=<TOKEN установки>"
//	@Param			message_id		path	string	true	"Message ID"
//	@Success		204
//	@Failure		400,403,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/messages/{message_id}/close [post]
func (c *Controller) PostClose() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		id, err := types.ParseMessageID(ectx.Param("message_id"))
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		if err := c.service.Close(ctx, ctxkey.Agent(ctx), id); err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.NoContent(http.StatusNoContent)
	}
}
