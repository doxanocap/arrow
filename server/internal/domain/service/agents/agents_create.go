package agents

import (
	"context"
	"errors"

	"braces.dev/errtrace"
	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Register creates an agent for a session that is not registered yet.
func (s *Service) Register(ctx context.Context, in dto.RegisterAgentIn) (entity.Agent, error) {
	candidate, err := entity.NewAgent(in.Key, in.Role, in.Description, in.Harness)
	if err != nil {
		return entity.Agent{}, errtrace.Wrap(err)
	}
	if err := candidate.SetCWD(in.CWD); err != nil {
		return entity.Agent{}, errtrace.Wrap(err)
	}
	candidate.SetSession(&in.Session)

	agent, err := s.repo.CreateAgent(ctx, candidate)
	switch {
	case errors.Is(err, errs.ErrAgentKeyConflict):
		return entity.Agent{}, errs.ErrConflict("agent key already exists").WithPrivateErrs(err)
	case errors.Is(err, errs.ErrAgentSessionConflict):
		return entity.Agent{}, errs.ErrConflict("session is already registered").WithPrivateErrs(err)
	case err != nil:
		return entity.Agent{}, errtrace.Wrap(err)
	}

	return agent, nil
}
