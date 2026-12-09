package worker

import (
	"context"

	"braces.dev/errtrace"
)

// ResolverService is the part of resolver.Service the job uses: it delivers
// stored messages and says when one was stored.
type ResolverService interface {
	Dispatch(ctx context.Context) error
	ReceiveSignal() <-chan struct{}
}

type MessageDispatchJob struct {
	resolver ResolverService
}

func NewMessageDispatchJob(resolver ResolverService) *MessageDispatchJob {
	return &MessageDispatchJob{resolver: resolver}
}

func (j *MessageDispatchJob) Name() string {
	return "message_dispatch"
}

func (j *MessageDispatchJob) Run(ctx context.Context) error {
	return errtrace.Wrap(j.resolver.Dispatch(ctx))
}

// Wakeup starts a run as soon as a message is stored.
func (j *MessageDispatchJob) Wakeup() <-chan struct{} {
	return j.resolver.ReceiveSignal()
}
