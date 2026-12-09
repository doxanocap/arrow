package dto

import "github.com/doxanocap/arrow/server/internal/domain/entity/types"

type AgentFilter struct {
	ID *types.ID
	Key *types.AgentKey
	Keys []types.AgentKey
	Harness *types.Harness
	Session *string
}

type AgentUpdate struct {
	// Key renames the agent; messages and inbox keep their links by agents.id.
	Key *types.AgentKey
	Role *string
	Description *string
	Harness *types.Harness
	Session *string
	CWD *types.CWD
}
