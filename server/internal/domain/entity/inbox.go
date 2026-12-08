package entity

import (
	"time"

	"braces.dev/errtrace"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/google/uuid"
)

// Inbox records one recipient's participation in a message.
type Inbox struct {
	messageID uuid.UUID
	receiverID types.ID
	deliveryState string
	receivedAt *time.Time
	respondedAt *time.Time
	responseID *uuid.UUID
}

// NewInbox starts delivery as pending. The owner has no transport: the window
// reads its inbox directly, so a row for user starts as queued.
func NewInbox(messageID uuid.UUID, recipient Agent) (Inbox, error) {
	inbox := Inbox{
		messageID: messageID,
		receiverID: recipient.ID(),
		deliveryState: "pending",
	}
	if recipient.Key() == types.UserAgentKey {
		inbox.deliveryState = "queued"
	}
	if err := inbox.Validate(); err != nil {
		return Inbox{}, errtrace.Wrap(err)
	}

	return inbox, nil
}

func ScanInbox(
	messageID uuid.UUID,
	receiverID types.ID,
	deliveryState string,
	receivedAt, respondedAt *time.Time,
	responseID *uuid.UUID,
) (Inbox, error) {
	inbox := Inbox{
		messageID: messageID,
		receiverID: receiverID,
		deliveryState: deliveryState,
		receivedAt: receivedAt,
		respondedAt: respondedAt,
		responseID: responseID,
	}
	if err := inbox.Validate(); err != nil {
		return Inbox{}, errtrace.Wrap(err)
	}

	return inbox, nil
}

func (i Inbox) Validate() error {
	if i.messageID == uuid.Nil || !i.receiverID.IsValid() {
		return errtrace.New("invalid inbox identifiers")
	}
	switch i.deliveryState {
	case "pending", "queued", "rejected", "unknown":
	default:
		return errtrace.New("invalid inbox delivery state")
	}
	if i.respondedAt != nil && (i.receivedAt == nil || i.respondedAt.Before(*i.receivedAt)) {
		return errtrace.New("invalid inbox timestamps")
	}
	if i.responseID != nil && (*i.responseID == uuid.Nil || i.respondedAt == nil) {
		return errtrace.New("invalid inbox response ID")
	}

	return nil
}

func (i Inbox) MessageID() uuid.UUID { return i.messageID }
func (i Inbox) ReceiverID() types.ID { return i.receiverID }
func (i Inbox) DeliveryState() string { return i.deliveryState }
func (i Inbox) ReceivedAt() *time.Time { return i.receivedAt }
func (i Inbox) RespondedAt() *time.Time { return i.respondedAt }
func (i Inbox) ResponseID() *uuid.UUID { return i.responseID }

func (i *Inbox) SetResponded(at time.Time, responseID *uuid.UUID) {
	i.respondedAt = &at
	i.responseID = responseID
}

func (i Inbox) State() types.InboxState {
	if i.receivedAt == nil {
		return types.InboxWaiting
	}
	if i.respondedAt == nil {
		return types.InboxReceived
	}
	return types.InboxResponded
}

