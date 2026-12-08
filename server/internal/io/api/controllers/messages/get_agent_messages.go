package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

// GetMessages godoc
//
//	@Summary		Получить сообщения по фильтрам
//	@Description	Без фильтров отдаёт общую ленту всех агентов: новые первыми, курсор листает к более старым. С фильтрами agent_key, request_id, from или to порядок от старых к новым, как раньше; фильтры можно сочетать. Просмотр не меняет состояние сообщений.
//	@Tags			messages
//	@Produce		json
//	@Param			agent_key	query		string	false	"Участник сообщения"
//	@Param			request_id	query		string	false	"UUID цепочки"
//	@Param			from		query		string	false	"Отправитель"
//	@Param			to			query		string	false	"Получатель"
//	@Param			peer		query		string	false	"Участник переписки в обоих направлениях"
//	@Param			after		query		string	false	"Курсор"
//	@Param			limit		query		int		false	"Размер страницы"
//	@Success		200			{object}	models.MessagePage
//	@Failure		400,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/messages [get]
func (c *Controller) GetMessages() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		in, page, err := handleGetMessagesIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		pageOut, err := c.service.ListMessages(ectx.Request().Context(), in, page)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.MessagePage).FromDTO(pageOut))
	}
}

type getMessagesReq struct {
	AgentKey  types.AgentKey `query:"agent_key"`
	From      types.AgentKey `query:"from"`
	To        types.AgentKey `query:"to"`
	Peer      types.AgentKey `query:"peer"`
	RequestID string         `query:"request_id"`
}

func handleGetMessagesIn(ectx echo.Context) (dto.ListMessagesIn, dto.Page, error) {
	var req getMessagesReq
	if err := ectx.Bind(&req); err != nil {
		return dto.ListMessagesIn{}, dto.Page{}, errtrace.Wrap(err)
	}

	in := dto.ListMessagesIn{
		AgentKey: req.AgentKey,
		From:     req.From,
		To:       req.To,
		Peer:     req.Peer,
	}
	page, err := buildPageIn(ectx)
	if err != nil {
		return in, dto.Page{}, errtrace.Wrap(err)
	}

	keys := []types.AgentKey{req.AgentKey, req.From, req.To, req.Peer}
	for _, key := range keys {
		if key.IsZero() {
			continue
		}
		if err := key.Validate(); err != nil {
			return in, dto.Page{}, errtrace.Wrap(err)
		}
	}
	if req.RequestID != "" {
		id, err := uuid.Parse(req.RequestID)
		if err != nil || id == uuid.Nil {
			return in, dto.Page{}, errtrace.New("invalid request_id")
		}
		in.RequestID = &id
	}
	if !in.Peer.IsZero() && in.AgentKey.IsZero() {
		return in, dto.Page{}, errtrace.New("peer requires agent_key")
	}

	return in, page, nil
}
