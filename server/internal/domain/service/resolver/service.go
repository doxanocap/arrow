package resolver

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
)

type Repo interface {
	Tx(ctx context.Context, fn func(context.Context) error) error
	GetMessageForDelivery(ctx context.Context, now time.Time) (dto.MessageView, error)
	GetMessage(ctx context.Context, filter dto.GetMessageFilter) (dto.MessageView, error)
	CreateMessage(ctx context.Context, message entity.Message) (entity.Message, error)
	CreateInbox(ctx context.Context, inbox entity.Inbox) error
	GetAgentsByKeys(ctx context.Context, keys []types.AgentKey) (map[types.AgentKey]entity.Agent, error)
	UpdateInbox(ctx context.Context, filter dto.InboxFilter, fields dto.InboxUpdate) (int64, error)
	TelegramReplyID(ctx context.Context, uid uuid.UUID) (int64, error)
	CreateTelegramMessageLink(ctx context.Context, uid uuid.UUID, messageID int64) error
}

type CodexClient interface {
	Notify(ctx context.Context, recipient entity.Agent, text string) (entity.DeliveryResult, error)
}

type ClaudeClient interface {
	Notify(ctx context.Context, recipient entity.Agent, text string) (entity.DeliveryResult, error)
}

type TelegramClient interface {
	Send(ctx context.Context, chatID, replyTo int64, text string) (int64, error)
}

type Service struct {
	repo           Repo
	codex          CodexClient
	claude         ClaudeClient
	telegram       TelegramClient
	telegramConfig config.Telegram
	template       templates.Template
	// signal wakes Dispatch: one Store, one signal, one Dispatch run.
	signal chan struct{}
}

// signalBuffer is how many runs may wait. A signal over it is dropped and
// its message goes out on the ticker.
const signalBuffer = 64

func NewService(
	repo Repo,
	codex CodexClient,
	telegram TelegramClient,
	telegramConfig config.Telegram,
	template templates.Template,
	claude ClaudeClient,
) *Service {
	return &Service{
		repo:           repo,
		codex:          codex,
		claude:         claude,
		telegram:       telegram,
		telegramConfig: telegramConfig,
		template:       template,
		signal:         make(chan struct{}, signalBuffer),
	}
}
