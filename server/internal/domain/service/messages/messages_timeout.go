package messages

import (
	"context"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

func (s *Service) Timeouts(ctx context.Context, page dto.Page) (dto.MessagePage, error) {
	return s.repo.GetTimeoutMessages(ctx, page, time.Now().UTC())
}

func (s *Service) CheckTimeouts(ctx context.Context) (int64, error) {
	return s.repo.CountTimeouts(ctx, time.Now().UTC())
}
