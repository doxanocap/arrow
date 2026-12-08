package agents

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

// GetAgents godoc
//
//	@Summary	Получить реестр агентов
//	@Tags		agents
//	@Produce	json
//	@Success	200	{array}		models.PublicAgent
//	@Failure	500	{object}	errs.HTTPError
//	@Router		/api/v1/agents [get]
func (c *Controller) GetAgents() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		agents, err := c.service.List(ectx.Request().Context())
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.PublicAgents).FromEntity(agents))
	}
}
