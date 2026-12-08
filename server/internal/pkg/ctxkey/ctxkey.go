// Package ctxkey owns Arrow's context values and their typed accessors.
package ctxkey

import (
	"context"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
)

type ctxKey string

const (
	txCtxKey        ctxKey = "tx"
	agentCtxKey     ctxKey = "agent"
	requestIDCtxKey ctxKey = "request-id"
)

// WithTX attaches the repository-owned transaction value.
func WithTX(ctx context.Context, tx any) context.Context {
	return context.WithValue(ctx, txCtxKey, tx)
}

func TX(ctx context.Context) any {
	return ctx.Value(txCtxKey)
}

// WithAgent attaches a registry-resolved membership for the declared MVP identity.
func WithAgent(ctx context.Context, agent entity.Agent) context.Context {
	return context.WithValue(ctx, agentCtxKey, agent)
}

func Agent(ctx context.Context) entity.Agent {
	agent, _ := ctx.Value(agentCtxKey).(entity.Agent)
	return agent
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDCtxKey, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDCtxKey).(string)
	return id
}
