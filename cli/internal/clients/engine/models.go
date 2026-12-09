package engine

import (
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

// RegisterRequest identifies the agent session.
// It must never be written to diagnostic output.
type RegisterRequest struct {
	Key         string  `json:"agent_key"`
	Harness     string  `json:"harness"`
	Role        string  `json:"role"`
	Description string  `json:"description"`
	SessionID   string  `json:"session_id"`
	CWD         *string `json:"cwd,omitempty"`
}

type UpdateAgentRequest struct {
	Key         *string `json:"agent_key,omitempty"`
	Role        *string `json:"role,omitempty"`
	Description *string `json:"description,omitempty"`
	CWD         *string `json:"cwd,omitempty"`
	Harness     *string `json:"harness,omitempty"`
	SessionID   *string `json:"session_id,omitempty"`
}

type SendRequest struct {
	To             []string `json:"to,omitempty"`
	ReplyTo        string   `json:"reply_to,omitempty"`
	Text           string   `json:"text"`
	TimeoutSeconds int64    `json:"timeout_seconds,omitempty"`
	Steer          bool     `json:"steer,omitempty"`
	ParentUID      string   `json:"parent_uid,omitempty"`
}

type Page struct {
	After string
	Limit int
}

// Result keeps the engine JSON intact instead of reconstructing its response.
type Result struct {
	Body       []byte
	StatusCode int
	RequestID  string
}

type Agent struct {
	Harness     string  `json:"harness"`
	ID          string  `json:"agent_key"`
	Role        string  `json:"role"`
	Description string  `json:"description"`
	CWD         *string `json:"cwd"`
}

type Thread struct {
	ID        string  `json:"id"`
	Name      *string `json:"name"`
	UpdatedAt int64   `json:"updated_at"`
}

type ThreadPage struct {
	Threads    []Thread `json:"threads"`
	NextCursor *string  `json:"next_cursor"`
}

type Message struct {
	ID            string            `json:"id"`
	Type          types.MessageType `json:"type"`
	From          string            `json:"from"`
	To            string            `json:"to"`
	Source        string            `json:"source"`
	Text          string            `json:"text"`
	SentAt        string            `json:"sent_at"`
	ResponseID    *string           `json:"response_id"`
	ParentUID     *string           `json:"parent_uid"`
	RequestID     *string           `json:"request_id"`
	SteerState    *string           `json:"steer_state"`
	DeliveryState *string           `json:"delivery_state"`
	ReceivedAt    *string           `json:"received_at"`
	RespondedAt   *string           `json:"responded_at"`
	AckAt         *string           `json:"ack_at"`
	TimeoutAt     *string           `json:"timeout_at"`
}

type MessagePage struct {
	Messages []Message `json:"messages"`
	Next     string    `json:"next_after"`
}

// RecipientResult contains only the fields needed to classify a send outcome.
// The original JSON, including all other fields, is still returned to stdout.
type RecipientResult struct {
	To        string               `json:"to"`
	Error     types.RecipientError `json:"error"`
	ID        string               `json:"id"`
	ParentUID *string              `json:"parent_uid"`
	RequestID *string              `json:"request_id"`
}

type SendResult struct {
	Results []RecipientResult `json:"results"`
}

type ResponseResult struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

type Status struct {
	Agents   []BuiltinStatus `json:"agents"`
	Telegram struct {
		Enabled bool `json:"enabled"`
	} `json:"telegram"`
	// Master answers the owner's Telegram chat; set even when Telegram is off.
	Master    string       `json:"master"`
	LastError *StatusError `json:"last_error"`
}

type BuiltinStatus struct {
	Key       string  `json:"agent_key"`
	Available bool    `json:"available"`
	Error     *string `json:"error"`
}

// StatusError is the last failed background run.
type StatusError struct {
	Job   string    `json:"job"`
	Error string    `json:"error"`
	At    time.Time `json:"at"`
}
