package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Repo interface {
	Tx(ctx context.Context, fn func(context.Context) error) error
	GetAgent(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error)
	UpdateInbox(ctx context.Context, filter dto.InboxFilter, fields dto.InboxUpdate) (int64, error)
	UpdateMessage(ctx context.Context, filter dto.MessageFilter, fields dto.MessageUpdate) (int64, error)
	CompleteRequest(ctx context.Context, id uuid.UUID) error
	RequestForResponse(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	GetMessages(
		ctx context.Context,
		viewerID types.ID,
		filter dto.GetMessagesFilter,
		page dto.Page,
	) (dto.MessagePage, error)
	ListMessages(ctx context.Context, filter dto.ListMessagesIn, page dto.Page) (dto.MessagePage, error)
	CountTimeouts(ctx context.Context, now time.Time) (int64, error)
	GetTimeoutMessages(ctx context.Context, page dto.Page, now time.Time) (dto.MessagePage, error)
}
