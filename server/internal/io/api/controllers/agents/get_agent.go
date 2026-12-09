package agents

import (
	"context"
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// GetAgent godoc
//
//	@Summary	Get an agent
//	@Tags		agents
//	@Produce	json
//	@Param		agent_key	path		string	true	"Agent address"
//	@Success	200			{object}	models.PublicAgent
//	@Failure	400,404,500	{object}	errs.HTTPError
//	@Router		/api/v1/agents/{agent_key} [get]
func (c *Controller) GetAgent() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		key, err := types.ParseAgentKey(ectx.Param("agent_key"))
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		agent, err := c.service.Get(ectx.Request().Context(), dto.AgentFilter{Key: &key})
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.PublicAgent).FromEntity(agent))
	}
}

// GetOwnerAgent godoc
//
//	@Summary		Get the full data of an agent
//	@Description	For the owner window: harness, description, cwd and session_id.
//	@Tags			private
//	@Produce		json
//	@Param			X-Session-Key	header		string	true	"Owner window: owner=<TOKEN>"
//	@Param			agent_key		path		string	true	"Agent address"
//	@Success		200				{object}	models.OwnerAgent
//	@Failure		400,403,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/agents/{agent_key} [get]
func (c *Controller) GetOwnerAgent() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		ctx := ectx.Request().Context()
		if !isOwner(ctx) {
			return errs.ErrForbidden()
		}

		key, err := types.ParseAgentKey(ectx.Param("agent_key"))
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		agent, err := c.service.Get(ctx, dto.AgentFilter{Key: &key})
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.OwnerAgent).FromEntity(agent))
	}
}

// GetMasterPrompt godoc
//
//	@Summary		Get the master instruction
//	@Description	For the owner window: the instruction a built-in master session starts with, the same text a headless session receives. A new interactive session should start with it.
//	@Tags			private
//	@Produce		json
//	@Param			X-Session-Key	header		string	true	"Owner window: owner=<TOKEN>"
//	@Success		200				{object}	models.MasterPrompt
//	@Failure		400,403,404,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/master-prompt [get]
func (c *Controller) GetMasterPrompt() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		if !isOwner(ectx.Request().Context()) {
			return errs.ErrForbidden()
		}
		return ectx.JSON(http.StatusOK, models.MasterPrompt{Prompt: c.masterPrompt})
	}
}

// isOwner reports whether the caller is the owner's window: AgentContext maps
// owner=<TOKEN> to the user agent, which no session header can reach.
func isOwner(ctx context.Context) bool {
	return ctxkey.Agent(ctx).Key() == types.UserAgentKey
}

// GetCurrentAgent godoc
//
//	@Summary	Get the current agent
//	@Tags		private
//	@Produce	json
//	@Param		X-Session-Key	header		string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Success	200				{object}	models.Agent
//	@Failure	400,404,500		{object}	errs.HTTPError
//	@Router		/api/v1/private/agents/me [get]
func (c *Controller) GetCurrentAgent() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		agent := ctxkey.Agent(ectx.Request().Context())
		return ectx.JSON(http.StatusOK, new(models.Agent).FromEntity(agent))
	}
}
