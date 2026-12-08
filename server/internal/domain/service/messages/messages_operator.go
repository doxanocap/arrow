package messages

import (
	"context"
	"time"

	"braces.dev/errtrace"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Close finishes a message without a response: responded_at is set and
// response_id stays empty, so the request no longer blocks its recipient.
// Only the owner may do it.
func (s *Service) Close(ctx context.Context, caller entity.Agent, id uuid.UUID) error {
	if caller.Key() != types.UserAgentKey {
		return errs.ErrForbidden()
	}

	now := time.Now().UTC()
	count, err := s.repo.UpdateInbox(ctx, dto.InboxFilter{
		MessageID:   &id,
		Unresponded: true,
	}, dto.InboxUpdate{ReceivedAt: &now, RespondedAt: &now})
	if err != nil {
		return errtrace.Wrap(err)
	}
	if count == 0 {
		return errs.ErrConflict("message is already answered or closed")
	}

	return nil
}
