package agents

import (
	"fmt"
	"net/http"
	"strings"

	"braces.dev/errtrace"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

type registerAgentReq struct {
	Key         types.AgentKey `json:"agent_key" validate:"required" swaggertype:"string" example:"agent-1"`
	Harness     types.Harness  `json:"harness" validate:"required" enums:"codex,claude" example:"codex"`
	CWD         *types.CWD     `json:"cwd" validate:"required" swaggertype:"string" example:"/Users/me/project"`
	Role        string         `json:"role" validate:"required"`
	Description string         `json:"description"`
	Session     string         `json:"session_id" validate:"required"`
}

// PostAgent godoc
//
//	@Summary		Register an agent session
//	@Description	Creates an agent for a session that is not registered yet. Registering a key or session again returns 409; to change an agent use PATCH /api/v1/private/agents/{agent_key}. The addresses user, telegram, master-arrow, arrow-codex and arrow-claude are reserved.
//	@Tags			private
//	@Accept			json
//	@Produce		json
//	@Param			body			body		registerAgentReq	true	"Role and key of an existing session"
//	@Success		201				{object}	models.Agent
//	@Failure		400,409,413,500	{object}	errs.HTTPError
//	@Router			/api/v1/private/agents [post]
func (c *Controller) PostAgent() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		in, err := handlePostAgentIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		agent, err := c.service.Register(ectx.Request().Context(), in)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusCreated, new(models.Agent).FromEntity(agent))
	}
}

func handlePostAgentIn(ectx echo.Context) (dto.RegisterAgentIn, error) {
	var req registerAgentReq
	if err := ectx.Bind(&req); err != nil {
		return dto.RegisterAgentIn{}, errtrace.Wrap(err)
	}

	if err := req.Validate(); err != nil {
		return dto.RegisterAgentIn{}, errtrace.Wrap(err)
	}

	return dto.RegisterAgentIn{
		Key:         req.Key,
		Harness:     req.Harness,
		CWD:         req.CWD,
		Role:        req.Role,
		Description: req.Description,
		Session:     req.Session,
	}, nil
}

func (req registerAgentReq) Validate() error {
	if req.Key.IsZero() {
		return errtrace.New("agent_key is required")
	}
	if req.Key.IsReserved() {
		return errtrace.New("agent_key is reserved")
	}
	if err := req.Harness.ValidateSession(); err != nil {
		return errtrace.Wrap(err)
	}
	// Claude wakes a closed session in its folder; Codex threads keep theirs.
	if req.CWD == nil {
		return errtrace.New("cwd is required")
	}
	if err := validateSession(req.Harness, req.Session); err != nil {
		return errtrace.Wrap(err)
	}
	if err := validateRole(req.Role); err != nil {
		return errtrace.Wrap(err)
	}
	return errtrace.Wrap(validateDescription(req.Description))
}

func validateSession(harness types.Harness, session string) error {
	if strings.TrimSpace(session) == "" || strings.TrimSpace(session) != session {
		return errtrace.New("session_id is required")
	}
	if harness == types.HarnessClaude {
		parsed, err := uuid.Parse(session)
		if err != nil || parsed == uuid.Nil || parsed.String() != session {
			return errtrace.New("Claude session_id must be a full lowercase UUID")
		}
	}
	return nil
}

func validateRole(role string) error {
	if strings.TrimSpace(role) == "" || len(role) > maxRoleLength {
		return errtrace.Wrap(fmt.Errorf("role must be nonempty and at most %d bytes", maxRoleLength))
	}
	return nil
}

func validateDescription(description string) error {
	if len(description) > maxDescriptionLength {
		return errtrace.Wrap(fmt.Errorf("description must be at most %d bytes", maxDescriptionLength))
	}
	return nil
}
