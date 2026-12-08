package status

import (
	"context"
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

type Service interface {
	Get(ctx context.Context) (dto.Status, error)
}

type Controller struct {
	service Service
}

func New(service Service) Controller {
	return Controller{service: service}
}

// GetStatus godoc
//
//	@Summary		Состояние установки
//	@Description	Доступность arrow-codex и arrow-claude, подключение Telegram, текущий мастер и последняя ошибка фоновых задач.
//	@Tags			status
//	@Produce		json
//	@Success		200	{object}	models.Status
//	@Failure		500	{object}	errs.HTTPError
//	@Router			/api/v1/status [get]
func (c Controller) GetStatus() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		status, err := c.service.Get(ectx.Request().Context())
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.Status).FromDTO(status))
	}
}
