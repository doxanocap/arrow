package dto

import (
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type SendIn struct {
	To             []types.AgentKey
	Text           string
	TimeoutSeconds *int64
	Steer          bool
	ParentUID      *uuid.UUID
	ReplyTo        *uuid.UUID
}
