package entity

import (
	"fmt"
	"time"
	"unicode/utf8"

	"braces.dev/errtrace"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/google/uuid"
)

// defaultRequestTimeout is the reply deadline of a request whose sender set
// none, so an unanswered request stops blocking its recipient after it.
const defaultRequestTimeout = 10 * time.Minute

// Message owns one content and the common reply deadline of a send.
type Message struct {
	uid        uuid.UUID
	senderID   types.ID
	source     string
	text       string
	createdAt  time.Time
	deadline   *time.Time
	kind       types.MessageType
	ackAt      *time.Time
	parentUID  *uuid.UUID
	requestID  *string
}

func NewMessage(
	senderID types.ID,
	text string,
	kind types.MessageType,
	parent *Message,
) (Message, error) {
	message := Message{
		senderID:  senderID,
		text:      text,
		kind:      kind,
		createdAt: time.Now().UTC(),
	}
	if parent != nil {
		message.parentUID = new(parent.UID())
		message.requestID = parent.RequestID()
	} else if kind == types.MessageRequest {
		message.requestID = new(uuid.NewString())
	}
	if kind == types.MessageRequest {
		message.SetTimeout(int64(defaultRequestTimeout / time.Second))
	}
	if err := message.Validate(); err != nil {
		return Message{}, errtrace.Wrap(err)
	}

	return message, nil
}

func ScanMessage(
	uid uuid.UUID,
	senderID types.ID,
	source, text string,
	kind types.MessageType,
	at time.Time,
	deadline, ackAt *time.Time,
	parentUID *uuid.UUID,
	requestID *string,
) (Message, error) {
	message := Message{
		uid:        uid,
		senderID:   senderID,
		source:     source,
		text:       text,
		kind:       kind,
		createdAt:  at,
		deadline:   deadline,
		ackAt:      ackAt,
		parentUID:  parentUID,
		requestID:  requestID,
	}
	if err := message.Validate(); err != nil {
		return Message{}, errtrace.Wrap(err)
	}

	return message, nil
}

func (m Message) Validate() error {
	if m.senderID.IsValid() == (m.source != "") || m.senderID < 0 {
		return errtrace.New("message requires one sender or external source")
	}
	if m.text == "" && m.kind == types.MessageRequest {
		return errtrace.New("message text must not be empty")
	}
	if err := m.kind.Validate(); err != nil {
		return errtrace.Wrap(err)
	}
	// Existing messages remain readable when a creation limit changes.
	if m.uid == uuid.Nil && m.kind == types.MessageSteer && utf8.RuneCountInString(m.text) > types.MaxSteerLength {
		return errtrace.Wrap(fmt.Errorf("steer text must be at most %d characters", types.MaxSteerLength))
	}
	if m.parentUID != nil && *m.parentUID == uuid.Nil {
		return errtrace.New("parent message UID is nil")
	}
	if m.requestID != nil {
		if _, err := uuid.Parse(*m.requestID); err != nil {
			return errtrace.Wrap(err)
		}
	}
	if m.deadline != nil && (m.kind != types.MessageRequest || !m.deadline.After(m.createdAt)) {
		return errtrace.New("deadline requires a request and must be after sent time")
	}
	if m.ackAt != nil && m.ackAt.Before(m.createdAt) {
		return errtrace.New("ack time must not precede sent time")
	}

	return nil
}

func (m Message) UID() uuid.UUID          { return m.uid }
func (m Message) SenderID() types.ID      { return m.senderID }
func (m Message) Source() string          { return m.source }
func (m Message) Text() string            { return m.text }
func (m Message) CreatedAt() time.Time    { return m.createdAt }
func (m Message) Deadline() *time.Time    { return m.deadline }
func (m Message) Type() types.MessageType { return m.kind }
func (m Message) AckAt() *time.Time       { return m.ackAt }
func (m Message) ParentUID() *uuid.UUID   { return m.parentUID }
func (m Message) RequestID() *string      { return m.requestID }

func (m *Message) SetTimeout(seconds int64) {
	deadline := m.createdAt.Add(time.Duration(seconds) * time.Second)
	m.deadline = &deadline
}

// SetAckAt preserves the first acknowledgement.
func (m *Message) SetAckAt(at time.Time) {
	if m.ackAt == nil {
		m.ackAt = &at
	}
}

// TimedOutAt derives expiration, including a late answer, without an event row.
func (m Message) TimedOutAt(answeredAt *time.Time, now time.Time) *time.Time {
	if m.deadline == nil || now.Before(*m.deadline) {
		return nil
	}
	if answeredAt != nil && !answeredAt.After(*m.deadline) {
		return nil
	}

	return m.deadline
}
