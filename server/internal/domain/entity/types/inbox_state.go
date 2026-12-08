package types

import "braces.dev/errtrace"

// InboxState describes one recipient's progress with a message.
type InboxState string

const (
	InboxWaiting   InboxState = "waiting"
	InboxReceived  InboxState = "received"
	InboxResponded InboxState = "responded"
)

func ParseInboxState(value string) (InboxState, error) {
	switch InboxState(value) {
	case InboxWaiting, InboxReceived, InboxResponded:
		return InboxState(value), nil
	default:
		return "", errtrace.New("unknown inbox state")
	}
}

func (s InboxState) Validate() error {
	_, err := ParseInboxState(string(s))
	return errtrace.Wrap(err)
}

func (s InboxState) String() string { return string(s) }
