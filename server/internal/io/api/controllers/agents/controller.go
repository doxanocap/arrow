package agents

import (
	"context"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Service interface {
	Register(ctx context.Context, in dto.RegisterAgentIn) (entity.Agent, error)
	Update(ctx context.Context, key types.AgentKey, fields dto.AgentUpdate) (entity.Agent, error)
	List(ctx context.Context) ([]entity.Agent, error)
	Get(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error)
}

type Controller struct {
	service      Service
	masterPrompt string
}

func New(service Service) Controller {
	return Controller{service: service}
}

// WithMasterPrompt sets the instruction served by GetMasterPrompt.
func (c Controller) WithMasterPrompt(prompt string) Controller {
	c.masterPrompt = prompt
	return c
}
