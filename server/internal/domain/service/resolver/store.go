package resolver

import (
	"context"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Store is the only way a message enters Arrow; Dispatch is the only way one
// leaves. The API (messages.Send) and the Telegram poll call it inside their
// own transaction. It resolves the address (master-arrow is TELEGRAM_MASTER),
// saves the message with an inbox row for the recipient and wakes Dispatch.
//
// The wake-up goes out before the caller commits. SQLite has a single
// connection, so Dispatch reads the row only after that commit, and after a
// rollback it finds nothing.
func (s *Service) Store(ctx context.Context, message entity.Message, to types.AgentKey) (entity.Message, error) {
	if to.IsMaster() {
		to = s.telegramConfig.Master
	}
	agents, err := s.repo.GetAgentsByKeys(ctx, []types.AgentKey{to})
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}
	recipient, ok := agents[to]
	if !ok {
		return entity.Message{}, errs.ErrRecipientNotFound
	}

	message, err = s.repo.CreateMessage(ctx, message)
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}
	inbox, err := entity.NewInbox(message.UID(), recipient)
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}
	if err := s.repo.CreateInbox(ctx, inbox); err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}

	s.TriggerSignal()
	return message, nil
}

// TriggerSignal asks for one Dispatch run; Store calls it for every message.
// It never blocks: over signalBuffer the signal is dropped and the ticker
// delivers the message.
func (s *Service) TriggerSignal() {
	select {
	case s.signal <- struct{}{}:
	default:
	}
}

// ReceiveSignal is what the dispatch worker waits on besides its ticker.
func (s *Service) ReceiveSignal() <-chan struct{} { return s.signal }
