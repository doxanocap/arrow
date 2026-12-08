package status

import (
	"context"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/service/status/contracts"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
)

type Service struct {
	agents   contracts.Agents
	jobs     contracts.Jobs
	telegram config.Telegram
}

func NewService(
	agents contracts.Agents,
	jobs contracts.Jobs,
	telegram config.Telegram,
) *Service {
	return &Service{
		agents:   agents,
		jobs:     jobs,
		telegram: telegram,
	}
}

// Get collects what the owner's window shows without reading logs.
func (s *Service) Get(_ context.Context) (dto.Status, error) {
	return dto.Status{
		Builtins: []dto.BuiltinStatus{
			{Key: types.CodexAgentKey, Err: s.agents.BuiltinErr(types.CodexAgentKey)},
			{Key: types.ClaudeAgentKey, Err: s.agents.BuiltinErr(types.ClaudeAgentKey)},
		},
		Telegram:  s.telegram.Enabled(),
		Master:    s.telegram.Master,
		LastError: s.jobs.LastError(),
	}, nil
}
