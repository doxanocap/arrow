package messages

import (
	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

func buildPageIn(ectx echo.Context) (dto.Page, error) {
	var req models.PageRequest
	if err := ectx.Bind(&req); err != nil {
		return dto.Page{}, errtrace.Wrap(err)
	}

	page, err := req.ToDTO()
	return page, errtrace.Wrap(err)
}
