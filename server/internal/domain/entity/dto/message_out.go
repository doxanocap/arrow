package dto

import (
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// RecipientResult exposes partial fanout outcomes without hiding committed messages.
type RecipientResult struct {
	To types.AgentKey
	MessageID *uuid.UUID
	Error error
	ParentUID *uuid.UUID
	RequestID *string
}

// SetMessage fills the result from a stored message, or records the error.
func (r *RecipientResult) SetMessage(message entity.Message, err error) {
	if err != nil {
		r.Error = err
		return
	}
	r.MessageID = new(message.UID())
	r.ParentUID = message.ParentUID()
	r.RequestID = message.RequestID()
}

// MessageView joins a message, its inbox and both agents for one recipient.
type MessageView struct {
	Message entity.Message
	Sender entity.Agent
	Recipient entity.Agent
	State entity.Inbox
}

type MessagePage struct {
	Messages []MessageView
	Next *Cursor
}
