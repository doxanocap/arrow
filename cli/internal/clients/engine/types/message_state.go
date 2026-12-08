package types

type MessageState string

const (
	MessageWaiting   MessageState = "waiting"
	MessageReceived  MessageState = "received"
	MessageResponded MessageState = "responded"
)
