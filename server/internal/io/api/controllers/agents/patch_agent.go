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
	Role        *string        `json:"role" example:"review"`
	Description *string        `json:"description"`
	CWD         *types.CWD     `json:"cwd"`
	Harness     *types.Harness `json:"harness" enums:"codex,claude" swaggertype:"string" example:"claude"`
	Session     *string        `json:"session_id"`
}

// PatchAgent godoc
//
//	@Summary		Изменить агента
//	@Description	Меняет переданные поля агента. harness и session_id передаются вместе: так агент, включая master-arrow, переводится на другую сессию.
//	@Tags			private
//	@Accept			json
//	@Produce		json
//	@Param			agent_key		path		string			true	"Адрес агента"
//	@Param			body			body		updateAgentReq	true	"Изменяемые поля"
//	@Success		200				{object}	models.Agent
//	@Failure		400,404,409,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/agents/{agent_key} [patch]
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
	if err := req.Validate(); err != nil {
		return "", dto.AgentUpdate{}, errtrace.Wrap(err)
	}

	return key, dto.AgentUpdate{
		Role:        req.Role,
		Description: req.Description,
		Harness:     req.Harness,
		Session:     req.Session,
		CWD:         req.CWD,
	}, nil
}

func (req updateAgentReq) Validate() error {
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
