package types

import "braces.dev/errtrace"

// MessageType identifies requests, final responses and steer messages.
type MessageType string

const MaxSteerLength = 256

const (
	MessageRequest  MessageType = "request"
	MessageResponse MessageType = "response"
	MessageSteer    MessageType = "steer"
)

// ParseMessageType rejects unknown values when restoring a message.
func ParseMessageType(value string) (MessageType, error) {
	switch MessageType(value) {
	case MessageRequest, MessageResponse, MessageSteer:
		return MessageType(value), nil
	default:
		return "", errtrace.New("unknown message type")
	}
}

func (t MessageType) Validate() error {
	_, err := ParseMessageType(string(t))
	return errtrace.Wrap(err)
}

func (t MessageType) String() string { return string(t) }
