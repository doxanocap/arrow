package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// GetHistory godoc
//
//	@Summary		Read the history of a pair
//	@Description	Messages in both directions. Reading records the timestamps.
//	@Tags			agent
//	@Param			X-Session-Key	header	string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Produce		json
//	@Param			agent_key	path		string	true	"Address of the other agent"
//	@Param			after		query		string	false	"Cursor of the previous page"
//	@Param			limit		query		int		false	"Page size"	default(100)	minimum(1)	maximum(200)
//	@Success		200			{object}	models.MessagePage
//	@Failure		400,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/messages/history/{agent_key} [get]
//	@Router			/api/v1/user/messages/history/{agent_key} [get]
func (c *Controller) GetHistory() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		peer, page, err := handleGetHistoryIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		out, err := c.service.History(ctx, ctxkey.Agent(ctx), peer, page)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.MessagePage).FromDTO(out))
	}
}

func handleGetHistoryIn(ectx echo.Context) (types.AgentKey, dto.Page, error) {
	page, err := buildPageIn(ectx)
	if err != nil {
		return "", dto.Page{}, errtrace.Wrap(err)
	}

	peer, err := types.ParseAgentKey(ectx.Param("agent_key"))
	if err != nil {
		return "", dto.Page{}, errtrace.Wrap(err)
	}
	caller := ctxkey.Agent(ectx.Request().Context())
	if peer == caller.Key() {
		return "", dto.Page{}, errtrace.New("agent cannot request history with itself")
	}

	return peer, page, nil
}
