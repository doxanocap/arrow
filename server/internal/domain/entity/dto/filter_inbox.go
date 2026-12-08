package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type InboxFilter struct {
	MessageID   *uuid.UUID
	ReceiverID  *types.ID
	Unreceived  bool
	Unresponded bool
}

type InboxUpdate struct {
	ReceivedAt    *time.Time
	RespondedAt   *time.Time
	ResponseID    uuid.UUID
	DeliveryState *string
	AttemptedAt   *time.Time
}
