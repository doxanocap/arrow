package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Agent struct {
	Key         types.AgentKey `json:"agent_key" swaggertype:"string" example:"agent-1"`
	Role        string         `json:"role"`
	Description string         `json:"description"`
	Harness     types.Harness  `json:"harness" swaggertype:"string" enums:"codex,claude,system"`
	CWD         *types.CWD     `json:"cwd"`
}

func (m *Agent) FromEntity(a entity.Agent) Agent {
	return Agent{
		Key:         a.Key(),
		Role:        a.Role(),
		Description: a.Description(),
		Harness:     a.Harness(),
		CWD:         a.CWD(),
	}
}

type Agents []Agent

// OwnerAgent is the agent as the owner's window sees it. SessionID lets the
// owner resume the agent's session; the public and session APIs never return it.
type OwnerAgent struct {
	Key         types.AgentKey `json:"agent_key" swaggertype:"string" example:"agent-1"`
	Role        string         `json:"role"`
	Description string         `json:"description"`
	Harness     types.Harness  `json:"harness" swaggertype:"string" enums:"codex,claude,system"`
	CWD         *types.CWD     `json:"cwd"`
	SessionID   *string        `json:"session_id" extensions:"x-nullable"`
}

func (m *OwnerAgent) FromEntity(a entity.Agent) OwnerAgent {
	return OwnerAgent{
		Key:         a.Key(),
		Role:        a.Role(),
		Description: a.Description(),
		Harness:     a.Harness(),
		CWD:         a.CWD(),
		SessionID:   a.Session(),
	}
}

type OwnerAgents []OwnerAgent

func (m *OwnerAgents) FromEntity(agents []entity.Agent) OwnerAgents {
	return lo.Map(agents, func(agent entity.Agent, _ int) OwnerAgent {
		return new(OwnerAgent).FromEntity(agent)
	})
}

// MasterPrompt is the instruction a built-in master session starts with.
type MasterPrompt struct {
	Prompt string `json:"prompt"`
}

type PublicAgent struct {
	Key  types.AgentKey `json:"agent_key" swaggertype:"string"`
	Role string         `json:"role"`
}

func (m *PublicAgent) FromEntity(a entity.Agent) PublicAgent {
	return PublicAgent{Key: a.Key(), Role: a.Role()}
}

type PublicAgents []PublicAgent

func (m *PublicAgents) FromEntity(agents []entity.Agent) PublicAgents {
	return lo.Map(agents, func(agent entity.Agent, _ int) PublicAgent {
		return new(PublicAgent).FromEntity(agent)
	})
}

func (m *Agents) FromEntity(agents []entity.Agent) Agents {
	return lo.Map(agents, func(agent entity.Agent, _ int) Agent {
		return new(Agent).FromEntity(agent)
	})
}

type Message struct {
	// ID identifies the message sent to one recipient.
	ID          uuid.UUID         `json:"id"`
	Type        types.MessageType `json:"type" enums:"request,response,steer"`
	From        *types.AgentKey   `json:"from" swaggertype:"string" extensions:"x-nullable"`
	To          *types.AgentKey   `json:"to" swaggertype:"string" extensions:"x-nullable"`
	Source      string            `json:"source,omitempty" example:"telegram"`
	Text        string            `json:"text"`
	SentAt      time.Time         `json:"sent_at"`
	ReceivedAt  *time.Time        `json:"received_at" extensions:"x-nullable"`
	TimeoutAt   *time.Time        `json:"timeout_at" extensions:"x-nullable"`
	RespondedAt *time.Time        `json:"responded_at" extensions:"x-nullable"`
	// Time the author of the request explicitly acknowledged the response.
	AckAt         *time.Time `json:"ack_at" extensions:"x-nullable"`
	ResponseID    *uuid.UUID `json:"response_id" extensions:"x-nullable"`
	ParentUID     *uuid.UUID `json:"parent_uid,omitempty"`
	RequestID     *string    `json:"request_id" extensions:"x-nullable"`
	DeliveryState string     `json:"delivery_state"`
	SteerState    *string    `json:"steer_state,omitempty"`
}

func (m *Message) FromDTO(view dto.MessageView) Message {
	message := view.Message
	state := view.State

	deliveryState := state.DeliveryState()
	var steerState *string
	if message.Type() == types.MessageSteer {
		steerState = &deliveryState
	}

	return Message{
		ID:            message.UID(),
		Type:          message.Type(),
		From:          new(view.Sender.Key()),
		To:            new(view.Recipient.Key()),
		Source:        message.Source(),
		Text:          message.Text(),
		SentAt:        message.CreatedAt(),
		ReceivedAt:    state.ReceivedAt(),
		TimeoutAt:     message.Deadline(),
		RespondedAt:   state.RespondedAt(),
		AckAt:         message.AckAt(),
		ResponseID:    state.ResponseID(),
		ParentUID:     message.ParentUID(),
		RequestID:     message.RequestID(),
		DeliveryState: deliveryState,
		SteerState:    steerState,
	}
}

type Messages []Message

func (m *Messages) FromDTO(messages []dto.MessageView) Messages {
	return lo.Map(messages, func(message dto.MessageView, _ int) Message {
		return new(Message).FromDTO(message)
	})
}

type RecipientError struct {
	To     types.AgentKey `json:"to" swaggertype:"string"`
	Reason string         `json:"reason"`
}

type SendResult struct {
	Results []SendRecipientResult `json:"results"`
}

type SendRecipientResult struct {
	To        *types.AgentKey `json:"to,omitempty" swaggertype:"string"`
	ID        *uuid.UUID      `json:"id,omitempty"`
	Error     string          `json:"error,omitempty"`
	ParentUID *uuid.UUID      `json:"parent_uid,omitempty"`
	RequestID *string         `json:"request_id" extensions:"x-nullable"`
}

func (m *SendResult) FromDTO(results []dto.RecipientResult) SendResult {
	out := SendResult{Results: make([]SendRecipientResult, 0, len(results))}
	for _, result := range results {
		var errorText string
		if result.Error != nil {
			errorText = result.Error.Error()
		}

		var to *types.AgentKey
		if !result.To.IsZero() {
			to = new(result.To)
		}

		out.Results = append(out.Results, SendRecipientResult{
			To:        to,
			ID:        result.MessageID,
			Error:     errorText,
			ParentUID: result.ParentUID,
			RequestID: result.RequestID,
		})
	}

	return out
}

type MessagePage struct {
	Messages []Message `json:"messages"`
	Next     string    `json:"next_after"`
}

func (m *MessagePage) FromDTO(page dto.MessagePage) MessagePage {
	var next string
	if page.Next != nil {
		next = page.Next.Encode()
	}
	return MessagePage{
		Messages: new(Messages).FromDTO(page.Messages),
		Next:     next,
	}
}

type BuiltinStatus struct {
	Key       types.AgentKey `json:"agent_key" swaggertype:"string"`
	Available bool           `json:"available"`
	Error     *string        `json:"error" extensions:"x-nullable"`
}

type TelegramStatus struct {
	Enabled bool `json:"enabled"`
}

type JobError struct {
	Job   string    `json:"job"`
	Error string    `json:"error"`
	At    time.Time `json:"at"`
}

type Status struct {
	Agents    []BuiltinStatus `json:"agents"`
	Telegram  TelegramStatus  `json:"telegram"`
	Master    types.AgentKey  `json:"master" swaggertype:"string"`
	LastError *JobError       `json:"last_error" extensions:"x-nullable"`
}

func (m *Status) FromDTO(status dto.Status) Status {
	out := Status{
		Agents: lo.Map(status.Builtins, func(builtin dto.BuiltinStatus, _ int) BuiltinStatus {
			item := BuiltinStatus{Key: builtin.Key, Available: builtin.Err == nil}
			if builtin.Err != nil {
				item.Error = new(builtin.Err.Error())
			}
			return item
		}),
		Telegram: TelegramStatus{Enabled: status.Telegram},
		Master:   status.Master,
	}
	if status.LastError != nil {
		out.LastError = &JobError{Job: status.LastError.Job, Error: status.LastError.Error, At: status.LastError.At}
	}
	return out
}
