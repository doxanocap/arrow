package resolver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"braces.dev/errtrace"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// dispatchTimeout bounds one run with its transaction: SQLite has a single
// connection, so every other write waits while a delivery is in flight.
const dispatchTimeout = 5 * time.Second

// Dispatch is the only way a stored message leaves Arrow; Store is the only
// way one enters. One run makes one attempt.
//
//  1. Store saves a message with a pending inbox row and wakes delivery.
//     A row for user starts queued: the window reads it, nothing is sent.
//  2. The worker runs Dispatch on its ticker and on every signal (ReceiveSignal).
//  3. Dispatch takes the row whose turn came (GetMessageForDelivery) and
//     hands it to deliverMessage, which picks Telegram, Codex or Claude.
//  4. The row gets the transport's state and the attempt time. A failed row
//     stays waiting at the back of the queue, so it never blocks the others.
func (s *Service) Dispatch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, dispatchTimeout)
	defer cancel()

	var deliverErr error
	err := s.repo.Tx(ctx, func(ctx context.Context) error {
		now := time.Now().UTC()
		message, err := s.repo.GetMessageForDelivery(ctx, now)
		if errors.Is(err, errs.ErrEntityNotFound) {
			return nil
		}
		if err != nil {
			return errtrace.Wrap(err)
		}

		delivery, err := s.deliverMessage(ctx, message.Message, message.Sender, message.Recipient)
		if err != nil {
			deliverErr = errtrace.Errorf("message %s: %w", message.Message.UID(), err)
		}

		_, err = s.repo.UpdateInbox(ctx, dto.InboxFilter{
			MessageID:  new(message.Message.UID()),
			ReceiverID: new(message.Recipient.ID()),
		}, dto.InboxUpdate{
			DeliveryState: new(string(delivery.Status)),
			AttemptedAt:   new(now),
		})
		return errtrace.Wrap(err)
	})

	return errtrace.Wrap(errors.Join(deliverErr, err))
}

// deliverMessage routes a message to its recipient's transport once. A failed
// attempt always carries a state: rejected unless the transport reported one.
func (s *Service) deliverMessage(
	ctx context.Context,
	message entity.Message,
	sender, recipient entity.Agent,
) (entity.DeliveryResult, error) {
	var (
		delivery entity.DeliveryResult
		err      error
		text     = s.formatMessage(message, sender, recipient)
	)
	switch {
	case recipient.Key() == types.TelegramAgentKey:
		delivery, err = s.sendTelegramReply(ctx, message, text)
	case recipient.Harness() == types.HarnessClaude:
		delivery, err = s.claude.Notify(ctx, recipient, text)
	case recipient.Harness() == types.HarnessCodex:
		delivery, err = s.codex.Notify(ctx, recipient, text)
	default:
		err = errtrace.Errorf("no transport for agent %s", recipient.Key())
	}
	if err != nil && delivery.Status == "" {
		delivery.Status = types.DeliveryRejected
	}

	return delivery, errtrace.Wrap(err)
}

// formatMessage renders a message for its recipient. Agents share one
// template; Telegram has one per message type and names the parent message.
func (s *Service) formatMessage(message entity.Message, sender, recipient entity.Agent) string {
	if recipient.Key() != types.TelegramAgentKey {
		return fmt.Sprintf(s.template.Agent.Message, message.Type(), message.UID(), sender.Key(), message.Text())
	}

	template := s.template.Telegram.Response
	switch message.Type() {
	case types.MessageRequest:
		template = s.template.Telegram.Request
	case types.MessageSteer:
		template = s.template.Telegram.Status
	}
	return fmt.Sprintf(template, sender.Key(), lo.FromPtr(message.ParentUID()), message.UID(), message.Text())
}

// sendTelegramReply sends to the owner; a response replies to the Telegram
// message of the request it answers. The link of both IDs lets later replies
// find each other. Once Telegram has the first part, the message stays queued
// even with an error, so it is not sent twice.
func (s *Service) sendTelegramReply(ctx context.Context, message entity.Message, text string) (entity.DeliveryResult, error) {
	var replyTo int64
	if message.Type() == types.MessageResponse {
		id, err := s.repo.TelegramReplyID(ctx, lo.FromPtr(message.ParentUID()))
		if err != nil {
			return entity.DeliveryResult{}, errtrace.Wrap(err)
		}
		replyTo = id
	}

	// A rejected first part means nothing reached the owner, so it is retried.
	// Once a part is sent, a retry would repeat it.
	messageID, err := s.telegram.Send(ctx, s.telegramConfig.OwnerID, replyTo, text)
	if err != nil && messageID == 0 {
		status := types.DeliveryUnknown
		if errors.Is(err, errs.ErrDeliveryRejected) {
			status = types.DeliveryRejected
		}
		return entity.DeliveryResult{Status: status}, errtrace.Wrap(err)
	}
	sendErr := err

	err = s.repo.CreateTelegramMessageLink(ctx, message.UID(), messageID)
	return entity.DeliveryResult{Status: types.DeliveryQueued}, errtrace.Wrap(errors.Join(sendErr, err))
}
