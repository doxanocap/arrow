package messages

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

// GetTimeouts godoc
//
//	@Summary		Получить просрочки по адресатам
//	@Description	Возвращает получателей с наступившим timeout_at и пустым responded_at. Для повторного обхода не передавайте after.
//	@Tags			messages
//	@Produce		json
//	@Param			after	query		string	false	"Курсор предыдущей страницы"
//	@Param			limit	query		int		false	"Maximum distinct messages; all expired recipients are included"	default(100)	minimum(1)	maximum(200)
//	@Success		200		{object}	models.MessagePage
//	@Failure		400,500	{object}	errs.HTTPError
//	@Router			/api/v1/timeouts [get]
func (c *Controller) GetTimeouts() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		in, err := handleGetTimeoutsIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		out, err := c.service.Timeouts(ectx.Request().Context(), in)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.MessagePage).FromDTO(out))
	}
}

func handleGetTimeoutsIn(ectx echo.Context) (dto.Page, error) {
	return buildPageIn(ectx)
}
