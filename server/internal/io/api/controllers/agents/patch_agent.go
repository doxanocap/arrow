package agents

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

type updateAgentReq struct {
	Key         *types.AgentKey `json:"agent_key" swaggertype:"string" example:"reviewer"`
	Role        *string         `json:"role" example:"review"`
	Description *string         `json:"description"`
	CWD         *types.CWD      `json:"cwd"`
	Harness     *types.Harness  `json:"harness" enums:"codex,claude" swaggertype:"string" example:"claude"`
	Session     *string         `json:"session_id"`
}

// PatchAgent godoc
//
//	@Summary		Change an agent
//	@Description	Changes the given fields of an agent. agent_key renames the agent and keeps its history; reserved addresses (user, telegram, master-arrow, arrow-codex, arrow-claude) cannot be renamed or taken, and an address already in use gives 409. harness and session_id are passed together: this moves an agent, including master-arrow, to another session.
//	@Tags			agent
//	@Accept			json
//	@Produce		json
//	@Param			agent_key				path		string			true	"Agent address"
//	@Param			body					body		updateAgentReq	true	"Fields to change"
//	@Success		200						{object}	models.Agent
//	@Failure		400,401,403,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/agents/{agent_key} [patch]
//	@Router			/api/v1/user/agents/{agent_key} [patch]
func (c *Controller) PatchAgent() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		key, fields, err := handlePatchAgentIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		agent, err := c.service.Update(ectx.Request().Context(), key, fields)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.Agent).FromEntity(agent))
	}
}

func handlePatchAgentIn(ectx echo.Context) (types.AgentKey, dto.AgentUpdate, error) {
	key, err := types.ParseAgentKey(ectx.Param("agent_key"))
	if err != nil {
		return "", dto.AgentUpdate{}, errtrace.Wrap(err)
	}

	var req updateAgentReq
	if err := ectx.Bind(&req); err != nil {
		return "", dto.AgentUpdate{}, errtrace.Wrap(err)
	}
	if err := req.Validate(key); err != nil {
		return "", dto.AgentUpdate{}, errtrace.Wrap(err)
	}

	return key, dto.AgentUpdate{
		Key:         req.Key,
		Role:        req.Role,
		Description: req.Description,
		Harness:     req.Harness,
		Session:     req.Session,
		CWD:         req.CWD,
	}, nil
}

func (req updateAgentReq) Validate(key types.AgentKey) error {
	if req == (updateAgentReq{}) {
		return errtrace.New("no fields to change")
	}
	if req.Key != nil && *req.Key != key {
		if key.IsReserved() {
			return errtrace.New("reserved agent cannot be renamed")
		}
		if req.Key.IsReserved() {
			return errtrace.New("agent_key is reserved")
		}
	}
	if (req.Harness == nil) != (req.Session == nil) {
		return errtrace.New("harness and session_id must be changed together")
	}
	if req.Harness != nil {
		if err := req.Harness.ValidateSession(); err != nil {
			return errtrace.Wrap(err)
		}
		if err := validateSession(*req.Harness, *req.Session); err != nil {
			return errtrace.Wrap(err)
		}
	}
	if req.Role != nil {
		if err := validateRole(*req.Role); err != nil {
			return errtrace.Wrap(err)
		}
	}
	if req.Description != nil {
		if err := validateDescription(*req.Description); err != nil {
			return errtrace.Wrap(err)
		}
	}
	return nil
}
