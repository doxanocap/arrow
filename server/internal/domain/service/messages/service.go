package messages

import (
	"github.com/doxanocap/arrow/server/internal/domain/service/messages/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
)

type Service struct {
	repo contracts.Repo
	resolver *resolver.Service
}

func NewService(
	repo contracts.Repo,
	resolver *resolver.Service,
) *Service {
	return &Service{
		repo: repo,
		resolver: resolver,
	}
}
