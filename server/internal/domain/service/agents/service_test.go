package agents_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/domain/service/agents"
	"github.com/doxanocap/arrow/server/internal/domain/service/agents/contracts"
)

type registerRepo struct {
	contracts.Repo
	err   error
	count int64
}

func (r *registerRepo) UpdateAgent(context.Context, dto.AgentFilter, dto.AgentUpdate) (int64, error) {
	return r.count, r.err
}

func (r *registerRepo) GetAgent(_ context.Context, filter dto.AgentFilter) (entity.Agent, error) {
	return entity.NewAgent(*filter.Key, "review", "", types.HarnessCodex)
}

func (r *registerRepo) CreateAgent(_ context.Context, agent entity.Agent) (entity.Agent, error) {
	return agent, r.err
}

type tenv struct {
	ctx     context.Context
	service *agents.Service
	repo    *registerRepo
	input   dto.RegisterAgentIn
}

func newTenv(t *testing.T) *tenv {
	t.Helper()

	repo := &registerRepo{}
	return &tenv{
		ctx:     t.Context(),
		service: agents.NewService(repo, nil),
		repo:    repo,
		input: dto.RegisterAgentIn{
			Key:     "reviewer",
			Role:    "review",
			Harness: types.HarnessCodex,
			Session: "review-session",
		},
	}
}

func TestRegister(t *testing.T) {
	t.Run("returns the registered agent", func(t *testing.T) {
		env := newTenv(t)

		agent, err := env.service.Register(env.ctx, env.input)

		if err != nil {
			t.Fatal(err)
		}
		if agent.Key() != env.input.Key || agent.Session() == nil || *agent.Session() != env.input.Session {
			t.Fatalf("unexpected registered agent: %+v", agent)
		}
	})

	t.Run("a taken key returns a conflict", func(t *testing.T) {
		env := newTenv(t)
		env.repo.err = errs.ErrAgentKeyConflict

		_, err := env.service.Register(env.ctx, env.input)

		var conflict *errs.HTTPError
		if !errors.As(err, &conflict) || conflict.StatusCode != http.StatusConflict {
			t.Fatalf("expected registration conflict, got %v", err)
		}
	})
}

func TestUpdate(t *testing.T) {
	role := "lead"
	fields := dto.AgentUpdate{Role: &role}

	t.Run("returns the changed agent", func(t *testing.T) {
		env := newTenv(t)
		env.repo.count = 1

		agent, err := env.service.Update(env.ctx, env.input.Key, fields)

		if err != nil {
			t.Fatal(err)
		}
		if agent.Key() != env.input.Key {
			t.Fatalf("agent_key = %q, want %q", agent.Key(), env.input.Key)
		}
	})

	t.Run("a rename returns the agent under the new address", func(t *testing.T) {
		env := newTenv(t)
		env.repo.count = 1
		key := types.AgentKey("critic")

		agent, err := env.service.Update(env.ctx, env.input.Key, dto.AgentUpdate{Key: &key})

		if err != nil {
			t.Fatal(err)
		}
		if agent.Key() != key {
			t.Fatalf("agent_key = %q, want %q", agent.Key(), key)
		}
	})

	for _, tc := range []struct {
		name   string
		count  int64
		err    error
		status int
	}{
		{"an unknown key returns 404", 0, nil, http.StatusNotFound},
		{"a taken session returns a conflict", 0, errs.ErrAgentSessionConflict, http.StatusConflict},
		{"a taken address returns a conflict", 0, errs.ErrAgentKeyConflict, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTenv(t)
			env.repo.count, env.repo.err = tc.count, tc.err

			_, err := env.service.Update(env.ctx, env.input.Key, fields)

			var httpErr *errs.HTTPError
			if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status {
				t.Fatalf("expected HTTP %d, got %v", tc.status, err)
			}
		})
	}
}
