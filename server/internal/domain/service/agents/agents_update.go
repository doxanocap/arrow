package agents

import (
	"context"
	"errors"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Update changes the stored fields of an existing agent. A new Key renames it:
// messages and inbox rows point to agents.id, so the history stays with the agent.
func (s *Service) Update(ctx context.Context, key types.AgentKey, fields dto.AgentUpdate) (entity.Agent, error) {
	count, err := s.repo.UpdateAgent(ctx, dto.AgentFilter{Key: &key}, fields)
	switch {
	case errors.Is(err, errs.ErrAgentKeyConflict):
		return entity.Agent{}, errs.ErrConflict("agent key already exists").WithPrivateErrs(err)
	case errors.Is(err, errs.ErrAgentSessionConflict):
		return entity.Agent{}, errs.ErrConflict("session is registered to another agent key").WithPrivateErrs(err)
	case err != nil:
		return entity.Agent{}, errtrace.Wrap(err)
	case count == 0:
		return entity.Agent{}, errs.ErrNotFound()
	}

	if fields.Key != nil {
		key = *fields.Key
	}
	return s.Get(ctx, dto.AgentFilter{Key: &key})
}
