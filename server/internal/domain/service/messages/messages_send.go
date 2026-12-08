package messages

import (
	"context"

	"braces.dev/errtrace"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Send stores a message through resolver.Store. With ReplyTo it answers an
// accepted request and closes it; otherwise it sends a request, steer or note
// to every address in To.
func (s *Service) Send(ctx context.Context, caller entity.Agent, in dto.SendIn) ([]dto.RecipientResult, error) {
	if in.ReplyTo != nil {
		return []dto.RecipientResult{s.reply(ctx, caller, *in.ReplyTo, in.Text)}, nil
	}

	return s.send(ctx, caller, in)
}

func (s *Service) send(ctx context.Context, caller entity.Agent, in dto.SendIn) ([]dto.RecipientResult, error) {
	kind := types.MessageRequest
	if in.Steer {
		kind = types.MessageSteer
	}

	var parent *entity.Message
	if in.ParentUID != nil {
		source, err := s.resolver.GetMessage(ctx, dto.GetMessageFilter{
			UID:        *in.ParentUID,
			ReceiverID: caller.ID(),
		})
		if err != nil {
			return nil, errtrace.Wrap(err)
		}
		parent = &source.Message
	}

	results := make([]dto.RecipientResult, len(in.To))
	for i, to := range in.To {
		results[i].To = to

		message, err := entity.NewMessage(caller.ID(), in.Text, kind, parent)
		if err != nil {
			results[i].Error = errtrace.Wrap(err)
			continue
		}
		if kind == types.MessageRequest && in.TimeoutSeconds != nil {
			message.SetTimeout(*in.TimeoutSeconds)
		}

		err = s.repo.Tx(ctx, func(ctx context.Context) error {
			message, err = s.resolver.Store(ctx, message, to)
			return errtrace.Wrap(err)
		})
		results[i].SetMessage(message, err)
	}

	return results, nil
}

// reply answers a request the caller accepted with take. The recipient is the
// request's sender, and the request is marked responded in the same transaction.
func (s *Service) reply(ctx context.Context, caller entity.Agent, requestID uuid.UUID, text string) dto.RecipientResult {
	var result dto.RecipientResult
	var message entity.Message
	err := s.repo.Tx(ctx, func(ctx context.Context) error {
		request, err := s.resolver.GetMessage(ctx, dto.GetMessageFilter{
			UID:                     requestID,
			ReceiverID:              caller.ID(),
			HideUndeliveredRequests: true,
		})
		if err != nil {
			return errtrace.Wrap(err)
		}
		if request.Message.Type() != types.MessageRequest || request.State.State() != types.InboxReceived {
			return errs.ErrConflict()
		}
		result.To = request.Sender.Key()

		message, err = entity.NewMessage(caller.ID(), text, types.MessageResponse, &request.Message)
		if err != nil {
			return errtrace.Wrap(err)
		}
		message, err = s.resolver.Store(ctx, message, result.To)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return errtrace.Wrap(s.completeRequest(ctx, caller, &request, message))
	})
	result.SetMessage(message, err)

	return result
}

func (s *Service) completeRequest(
	ctx context.Context,
	caller entity.Agent,
	request *dto.MessageView,
	response entity.Message,
) error {
	request.State.SetResponded(response.CreatedAt(), new(response.UID()))

	if err := request.State.Validate(); err != nil {
		return errtrace.Wrap(err)
	}

	updated, err := s.repo.UpdateInbox(ctx, dto.InboxFilter{
		MessageID:   new(request.Message.UID()),
		ReceiverID:  new(caller.ID()),
		Unresponded: true,
	}, dto.InboxUpdate{
		RespondedAt: new(response.CreatedAt()),
		ResponseID:  response.UID(),
	})
	if err != nil {
		return errtrace.Wrap(err)
	}
	if updated != 1 {
		return errs.ErrConflict().WithPrivateErrs(errs.ErrEntityConflict)
	}

	return nil
}
