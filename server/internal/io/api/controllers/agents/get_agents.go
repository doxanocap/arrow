package agents

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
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

// GetOwnerAgents godoc
//
//	@Summary		Получить полный реестр агентов
//	@Description	Для окна владельца: harness, description и cwd каждого агента. Ключи сессий не отдаются.
//	@Tags			private
//	@Produce		json
//	@Param			X-Session-Key	header		string	true	"Окно владельца: owner=<TOKEN>"
//	@Success		200				{array}		models.Agent
//	@Failure		400,403,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/agents [get]
func (c *Controller) GetOwnerAgents() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		ctx := ectx.Request().Context()
		if !isOwner(ctx) {
			return errs.ErrForbidden()
		}

		agents, err := c.service.List(ctx)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.Agents).FromEntity(agents))
	}
}
