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
	// stateDir is the folder of the built-in agents; empty means the working directory.
	stateDir string
}

// WithStateDir sets the folder in which the built-in agents run.
func (s *Service) WithStateDir(dir string) *Service {
	s.stateDir = dir
	return s
}

func NewService(repo contracts.Repo, clients map[types.Harness]contracts.SessionClient) *Service {
	return &Service{repo: repo, clients: clients}
}
