package contracts

import (
	"context"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

type Repo interface {
	CreateAgent(ctx context.Context, agent entity.Agent) (entity.Agent, error)
	GetAgents(ctx context.Context, filter dto.AgentFilter) ([]entity.Agent, error)
	GetAgent(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error)
	UpdateAgent(ctx context.Context, filter dto.AgentFilter, fields dto.AgentUpdate) (int64, error)
}

// SessionClient prepares the session of a built-in agent in its harness.
type SessionClient interface {
	PrepareSession(ctx context.Context, session *string, cwd string) (string, error)
}
