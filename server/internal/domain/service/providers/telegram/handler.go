package telegram

import (
	"context"

	"braces.dev/errtrace"

	telegramclient "github.com/doxanocap/arrow/server/internal/clients/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/service/providers/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
)

// Handlers serve the owner's Telegram messages; routes are set in
// providers.PollTelegram.
type Handlers struct {
	repo       contracts.Repository
	telegram   contracts.TelegramClient
	resolver   *resolver.Service
	codexCache contracts.CodexCache
	builtins   contracts.Builtins

	cfg config.Telegram
}

func NewHandlers(
	repo contracts.Repository,
	telegram contracts.TelegramClient,
	resolver *resolver.Service,
	codexCache contracts.CodexCache,
	builtins contracts.Builtins,
	cfg config.Telegram,
) *Handlers {
	return &Handlers{
		repo:       repo,
		telegram:   telegram,
		resolver:   resolver,
		codexCache: codexCache,
		builtins:   builtins,
		cfg:        cfg,
	}
}

// OwnerOnly passes only the owner's private text messages; anything else is
// skipped by moving the offset past it.
func (h *Handlers) OwnerOnly(next Handler) Handler {
	return func(ctx context.Context, update telegramclient.Update) error {
		if !update.Validate(h.cfg.OwnerID) {
			return errtrace.Wrap(h.repo.AdvanceTelegramOffset(ctx, update.ID+1))
		}

		return next(ctx, update)
	}
}

// Agents
//
//	Route:   /agents
//	Summary: lists built-in agents with state and the master mark, the
//	         registry, Codex threads and Claude sessions.
//	Reply:   Markdown to the command through telegram.Client.Send.
//	Offset:  advanced before the reply, so a failed reply is not repeated.
func (h *Handlers) Agents(ctx context.Context, update telegramclient.Update) error {
	agents, err := h.repo.GetAgents(ctx, dto.AgentFilter{})
	if err != nil {
		return errtrace.Wrap(err)
	}
	threads, codexUnavailable := h.codexCache.ListAgentThreads(agents)

	text := h.formatAgents(agents, threads, codexUnavailable)

	err = h.repo.AdvanceTelegramOffset(ctx, update.ID+1)
	if err != nil {
		return errtrace.Wrap(err)
	}

	_, err = h.telegram.Send(ctx, update.Message.Chat.ID, update.Message.ID, text)
	if err != nil {
		return errtrace.Wrap(err)
	}
	return nil
}

// Message
//
//	Route:   * (any other text)
//	Summary: stores the owner's message for the master through resolver.Store.
//	Kind:    request by default; steer for a reply to a bot message (its Arrow
//	         message becomes the parent) or for text starting with /steer.
//	         Steer text is cut to MaxSteerLength.
//	Effects: links the Telegram message to the Arrow message and advances the
//	         offset in the same transaction.
func (h *Handlers) Message(ctx context.Context, update telegramclient.Update) error {
	sender, err := h.repo.GetAgent(ctx, dto.AgentFilter{Key: new(types.TelegramAgentKey)})
	if err != nil {
		return errtrace.Wrap(err)
	}

	err = h.repo.Tx(ctx, func(ctx context.Context) error {
		var (
			parent *entity.Message
			kind   = types.MessageRequest
			text   = update.Message.Text
		)
		if update.Message.ReplyToMessage != nil {
			kind = types.MessageSteer
			note, err := h.repo.GetTelegramNote(
				ctx,
				update.Message.ReplyToMessage.ID,
				sender.ID(),
			)
			if err != nil {
				return errtrace.Wrap(err)
			}
			if note != nil {
				parent = &note.Message
			}
		} else if update.IsSteer() {
			kind = types.MessageSteer
		}


		// fixme: workaround for steer messages
		if kind == types.MessageSteer {
			characters := []rune(text)
			if len(characters) > types.MaxSteerLength {
				text = string(characters[:types.MaxSteerLength])
			}
		}

		message, err := entity.NewMessage(sender.ID(), text, kind, parent)
		if err != nil {
			return errtrace.Wrap(err)
		}

		stored, err := h.resolver.Store(ctx, message, types.MasterAgentKey)
		if err != nil {
			return errtrace.Wrap(err)
		}

		if update.Message.ID > 0 {
			err := h.repo.CreateTelegramMessageLink(
				ctx,
				stored.UID(),
				update.Message.ID,
			)
			if err != nil {
				return errtrace.Wrap(err)
			}
		}

		return errtrace.Wrap(h.repo.AdvanceTelegramOffset(ctx, update.ID+1))
	})
	if err != nil {
		return errtrace.Wrap(err)
	}

	return nil
}
