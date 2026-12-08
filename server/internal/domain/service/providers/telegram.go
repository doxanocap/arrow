package providers

import (
	"context"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/service/providers/telegram"
)

// PollTelegram receives one batch and serves it through the routes below, like
// HTTP routes: middlewares run first, then the first matching pattern wins.
// The worker owns repetition.
func (s *Service) PollTelegram(ctx context.Context) error {
	offset, err := s.repo.TelegramOffset(ctx)
	if err != nil {
		return errtrace.Wrap(err)
	}

	updates, err := s.telegram.GetUpdates(ctx, offset)
	if err != nil {
		return errtrace.Wrap(err)
	}

	router := telegram.NewRouter()
	router.Use(s.handlers.OwnerOnly)
	router.Handle("/agents", s.handlers.Agents)
	router.Handle("*", s.handlers.Message)

	return errtrace.Wrap(router.Serve(ctx, updates))
}
