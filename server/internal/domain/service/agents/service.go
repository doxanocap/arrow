package agents

import (
	"sync"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/service/agents/contracts"
)

type Service struct {
	repo    contracts.Repo
	clients map[types.Harness]contracts.SessionClient
	// builtins holds the outcome of PrepareBuiltins, which runs after the API starts.
	builtins sync.Map
}

func NewService(repo contracts.Repo, clients map[types.Harness]contracts.SessionClient) *Service {
	return &Service{repo: repo, clients: clients}
}
