package dto

import (
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// JobError is the latest failed background job run.
type JobError struct {
	Job   string
	Error string
	At    time.Time
}

// BuiltinStatus tells why a built-in agent is unavailable; Err is nil when it is ready.
type BuiltinStatus struct {
	Key types.AgentKey
	Err error
}

// Status is the installation state shown by the owner's window.
type Status struct {
	Builtins  []BuiltinStatus
	Telegram  bool
	Master    types.AgentKey
	LastError *JobError
}
