package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type MessageFilter struct {
	UID  uuid.UUID
	Type *types.MessageType
}

type GetMessageFilter struct {
	UID                     uuid.UUID
	ReceiverID              types.ID
	HideUndeliveredRequests bool
}

// GetMessagesFilter limits messages by recipient and conversation peer.
type GetMessagesFilter struct {
	ReceiverID *types.ID
	PeerID     *types.ID
}

type ListMessagesIn struct {
	AgentKey types.AgentKey
	Peer     types.AgentKey

	From types.AgentKey
	To   types.AgentKey

	RequestID *uuid.UUID
}

// Feed reports a list without filters: the owner's window reads the latest
// messages of the whole team, newest first.
func (in ListMessagesIn) Feed() bool {
	return in.AgentKey.IsZero() && in.From.IsZero() && in.To.IsZero() && in.RequestID == nil
}

type MessageUpdate struct {
	AckAt *time.Time
}
