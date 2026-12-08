package messages

import "time"

const (
	maxRecipients     = 32
	maxTextLength     = 16384
	maxTimeoutSeconds = int64((time.Duration(1<<63 - 1)) / time.Second)
)
