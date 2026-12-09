package contracts

import (
	"context"

	"github.com/google/uuid"

	client "github.com/doxanocap/arrow/server/internal/clients/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Repository interface {
	Tx(ctx context.Context, fn func(context.Context) error) error
	TelegramOffset(ctx context.Context) (int64, error)
	AdvanceTelegramOffset(ctx context.Context, nextOffset int64) error
	CreateTelegramMessageLink(ctx context.Context, uid uuid.UUID, messageID int64) error
	GetTelegramNote(ctx context.Context, messageID int64, receiverID types.ID) (*dto.MessageView, error)
	GetAgents(ctx context.Context, filter dto.AgentFilter) ([]entity.Agent, error)
	GetAgent(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error)
}

type TelegramClient interface {
	GetUpdates(ctx context.Context, offset int64) ([]client.Update, error)
	Send(ctx context.Context, chatID, replyTo int64, text string) (int64, error)
}

// Builtins reports why a built-in agent is not ready, nil when it is.
type Builtins interface {
	BuiltinErr(key types.AgentKey) error
}

type CodexCache interface {
	ListThreads(ctx context.Context, cwd, cursor string, refresh bool) (dto.ThreadPage, error)
	ListAgentThreads(agents []entity.Agent) ([]dto.Thread, bool)
}

// ClaudeCatalog lists Claude Code conversations found on disk.
type ClaudeCatalog interface {
	ListThreads(ctx context.Context, cwd types.CWD, page dto.Page) (dto.ThreadPage, error)
}
