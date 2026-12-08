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

func (s *Service) Inbox(ctx context.Context, caller entity.Agent, page dto.Page) (dto.MessagePage, error) {
	return s.repo.GetMessages(ctx, caller.ID(), dto.GetMessagesFilter{
		ReceiverID: new(caller.ID()),
	}, page)
}

func (s *Service) History(ctx context.Context, caller entity.Agent, peer types.AgentKey, page dto.Page) (dto.MessagePage, error) {
	agent, err := s.repo.GetAgent(ctx, dto.AgentFilter{Key: &peer})
	if err != nil {
		if errors.Is(err, errs.ErrEntityNotFound) {
			return dto.MessagePage{}, errs.ErrNotFound().WithPrivateErrs(err)
		}
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	return s.repo.GetMessages(ctx, caller.ID(), dto.GetMessagesFilter{
		PeerID: new(agent.ID()),
	}, page)
}

func (s *Service) ListMessages(
	ctx context.Context,
	in dto.ListMessagesIn,
	page dto.Page,
) (dto.MessagePage, error) {
	return s.repo.ListMessages(ctx, in, page)
}

func (s *Service) Take(ctx context.Context, caller entity.Agent, id uuid.UUID) error {
	err := s.repo.Tx(ctx, func(ctx context.Context) error {
		message, err := s.resolver.GetMessage(ctx, dto.GetMessageFilter{
			UID:                     id,
			ReceiverID:              caller.ID(),
			HideUndeliveredRequests: true,
		})
		if err != nil {
			return errtrace.Wrap(err)
		}

		if message.State.ReceivedAt() != nil {
			return nil
		}

		_, err = s.repo.UpdateInbox(ctx, dto.InboxFilter{
			MessageID:  &id,
			ReceiverID: new(caller.ID()),
		}, dto.InboxUpdate{ReceivedAt: new(time.Now().UTC())})
		return errtrace.Wrap(err)
	})

	return errtrace.Wrap(err)
}
