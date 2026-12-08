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

// Update changes the stored fields of an existing agent.
func (s *Service) Update(ctx context.Context, key types.AgentKey, fields dto.AgentUpdate) (entity.Agent, error) {
	count, err := s.repo.UpdateAgent(ctx, dto.AgentFilter{Key: &key}, fields)
	switch {
	case errors.Is(err, errs.ErrAgentSessionConflict):
		return entity.Agent{}, errs.ErrConflict("session is registered to another agent key").WithPrivateErrs(err)
	case err != nil:
		return entity.Agent{}, errtrace.Wrap(err)
	case count == 0:
		return entity.Agent{}, errs.ErrNotFound()
	}

	return s.Get(ctx, dto.AgentFilter{Key: &key})
}
