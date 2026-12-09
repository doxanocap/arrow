package agents

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
)

// builtinPrepareTimeout bounds one agent's first turn, so a hung harness
// leaves that agent unavailable instead of blocking the other one.
const builtinPrepareTimeout = 2 * time.Minute

var errBuiltinPreparing = errors.New("session is being prepared")

// PrepareBuiltins creates or resumes the sessions of arrow-codex and arrow-claude.
// An agent that cannot be prepared stays unavailable; the engine keeps running.
func (s *Service) PrepareBuiltins(ctx context.Context) {
	for _, key := range []types.AgentKey{types.CodexAgentKey, types.ClaudeAgentKey} {
		prepareCtx, cancel := context.WithTimeout(ctx, builtinPrepareTimeout)
		err := s.prepareBuiltin(prepareCtx, key)
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "built-in agent is unavailable", "agent_key", key, "error", err)
		}
		s.builtins.Store(key, err)
	}
}

func (s *Service) prepareBuiltin(ctx context.Context, key types.AgentKey) error {
	agent, err := s.repo.GetAgent(ctx, dto.AgentFilter{Key: &key})
	if err != nil {
		return errtrace.Wrap(err)
	}
	cwd, err := config.MasterCWD(s.stateDir)
	if err != nil {
		return errtrace.Wrap(err)
	}

	client, ok := s.clients[agent.Harness()]
	if !ok {
		return errtrace.Errorf("no client for %s", key)
	}
	session, err := client.PrepareSession(ctx, agent.Session(), cwd.String())
	if err != nil {
		return errtrace.Wrap(err)
	}

	_, err = s.repo.UpdateAgent(ctx, dto.AgentFilter{ID: new(agent.ID())}, dto.AgentUpdate{
		Session: &session,
		CWD:     &cwd,
	})
	return errtrace.Wrap(err)
}

// BuiltinErr reports why a built-in agent is unavailable; nil when it is ready.
func (s *Service) BuiltinErr(key types.AgentKey) error {
	err, ok := s.builtins.Load(key)
	if !ok {
		return errBuiltinPreparing
	}
	if err == nil {
		return nil
	}
	return err.(error)
}
