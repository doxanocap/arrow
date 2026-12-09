package providers

import (
	"github.com/doxanocap/arrow/server/internal/domain/service/providers/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/providers/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
)

type Service struct {
	repo       contracts.Repository
	telegram   contracts.TelegramClient
	codexCache contracts.CodexCache
	claude     contracts.ClaudeCatalog
	handlers   *telegram.Handlers
}

func NewService(
	repo contracts.Repository,
	tg contracts.TelegramClient,
	resolver *resolver.Service,
	codexCache contracts.CodexCache,
	builtins contracts.Builtins,
	cfg config.Telegram,
) *Service {
	return &Service{
		repo:       repo,
		telegram:   tg,
		codexCache: codexCache,
		handlers:   telegram.NewHandlers(repo, tg, resolver, codexCache, builtins, cfg),
	}
}

// WithClaudeCatalog enables the Claude conversation catalog.
func (s *Service) WithClaudeCatalog(catalog contracts.ClaudeCatalog) *Service {
	s.claude = catalog
	return s
}
