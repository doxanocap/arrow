package ctxkey

import "context"

// Detach preserves values while removing cancellation and deadlines.
// Callers must supply their own bounded lifetime.
func Detach(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}

type clearTxCtx struct {
	context.Context
}

// DetachTX masks only the transaction, retaining cancellation and other values.
func DetachTX(ctx context.Context) context.Context {
	return clearTxCtx{Context: ctx}
}

func (c clearTxCtx) Value(key any) any {
	if key == txCtxKey {
		return nil
	}
	return c.Context.Value(key)
}
