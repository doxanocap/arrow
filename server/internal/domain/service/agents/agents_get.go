package agents

import (
	"context"
	"errors"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

func (s *Service) List(ctx context.Context) ([]entity.Agent, error) {
	return s.repo.GetAgents(ctx, dto.AgentFilter{})
}

func (s *Service) Get(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error) {
	agent, err := s.repo.GetAgent(ctx, filter)
	if err != nil {
		if errors.Is(err, errs.ErrEntityNotFound) {
			return entity.Agent{}, errs.ErrNotFound().WithPrivateErrs(err)
		}
		return entity.Agent{}, errtrace.Wrap(err)
	}

	return agent, nil
}
