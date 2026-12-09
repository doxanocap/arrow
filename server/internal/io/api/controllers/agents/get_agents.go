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
//	@Summary	Get the agent registry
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
//	@Summary		Get the full agent registry
//	@Description	For the owner window: harness, description and cwd of every agent. Session keys are not returned.
//	@Tags			private
//	@Produce		json
//	@Param			X-Session-Key	header		string	true	"Owner window: owner=<TOKEN>"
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
