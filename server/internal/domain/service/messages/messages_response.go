package messages

import (
	"context"
	"errors"
	"time"

	"braces.dev/errtrace"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

func (s *Service) Ack(ctx context.Context, caller entity.Agent, id uuid.UUID) error {
	now := time.Now().UTC()

	err := s.repo.Tx(ctx, func(ctx context.Context) error {
		message, err := s.resolver.GetMessage(ctx, dto.GetMessageFilter{
			UID:                     id,
			ReceiverID:              caller.ID(),
			HideUndeliveredRequests: true,
		})
		if err != nil {
			return errtrace.Wrap(err)
		}
		if message.Message.Type() != types.MessageResponse {
			return errs.ErrConflict("ack confirms only a response; steer and notes need no ack")
		}

		requestUID, err := s.repo.RequestForResponse(ctx, id)
		if err != nil {
			if errors.Is(err, errs.ErrEntityNotFound) {
				return errs.ErrNotFound().WithPrivateErrs(err)
			}
			return errtrace.Wrap(err)
		}

		_, err = s.repo.UpdateInbox(ctx, dto.InboxFilter{
			MessageID:  &id,
			ReceiverID: new(caller.ID()),
		}, dto.InboxUpdate{ReceivedAt: &now})
		if err != nil {
			return errtrace.Wrap(err)
		}
		_, err = s.repo.UpdateMessage(ctx, dto.MessageFilter{
			UID:  id,
			Type: new(types.MessageResponse),
		}, dto.MessageUpdate{AckAt: &now})
		if err != nil {
			return errtrace.Wrap(err)
		}
		return errtrace.Wrap(s.repo.CompleteRequest(ctx, requestUID))
	})
	return errtrace.Wrap(err)
}
