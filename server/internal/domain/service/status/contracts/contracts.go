package contracts

import (
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Agents interface {
	BuiltinErr(key types.AgentKey) error
}

type Jobs interface {
	LastError() *dto.JobError
}
