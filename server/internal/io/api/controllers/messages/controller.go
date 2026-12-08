package messages

import (
	"context"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Service interface {
	Send(
		ctx context.Context,
		caller entity.Agent,
		in dto.SendIn,
	) ([]dto.RecipientResult, error)
	Inbox(
		ctx context.Context,
		caller entity.Agent,
		page dto.Page,
	) (dto.MessagePage, error)
	History(
		ctx context.Context,
		caller entity.Agent,
		peer types.AgentKey,
		page dto.Page,
	) (dto.MessagePage, error)
	ListMessages(
		ctx context.Context,
		in dto.ListMessagesIn,
		page dto.Page,
	) (dto.MessagePage, error)
	Ack(ctx context.Context, caller entity.Agent, id uuid.UUID) error
	Take(ctx context.Context, caller entity.Agent, id uuid.UUID) error
	Close(ctx context.Context, caller entity.Agent, id uuid.UUID) error
	Timeouts(ctx context.Context, page dto.Page) (dto.MessagePage, error)
}

type Controller struct {
	service Service
}

func New(service Service) Controller {
	return Controller{service: service}
}
