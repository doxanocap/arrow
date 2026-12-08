package dto

import "github.com/doxanocap/arrow/server/internal/domain/entity/types"

type RegisterAgentIn struct {
	Key types.AgentKey
	Harness types.Harness
	Role string
	Description string
	Session string
	CWD *types.CWD
}
