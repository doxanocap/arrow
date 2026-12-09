package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// GetInbox godoc
//
//	@Summary		Read own inbox
//	@Description	Incoming messages of the calling agent. Reading the list records the timestamps.
//	@Tags			agent
//	@Param			X-Session-Key	header	string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Produce		json
//	@Param			after		query		string	false	"Cursor of the previous page"
//	@Param			limit		query		int		false	"Page size"	default(100)	minimum(1)	maximum(200)
//	@Success		200			{object}	models.MessagePage
//	@Failure		400,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/messages/inbox [get]
//	@Router			/api/v1/user/messages/inbox [get]
func (c *Controller) GetInbox() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		page, err := buildPageIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		out, err := c.service.Inbox(ctx, ctxkey.Agent(ctx), page)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.MessagePage).FromDTO(out))
	}
}
