package worker

import (
	"context"

	"braces.dev/errtrace"
)

// MessagesService is the part of messages.Service the job uses.
type MessagesService interface {
	CheckTimeouts(ctx context.Context) (int64, error)
}

type MessageTimeoutJob struct {
	service MessagesService
}

func NewMessageTimeoutJob(service MessagesService) *MessageTimeoutJob {
	return &MessageTimeoutJob{service: service}
}

func (j *MessageTimeoutJob) Name() string {
	return "message_timeout"
}

func (j *MessageTimeoutJob) Run(ctx context.Context) error {
	_, err := j.service.CheckTimeouts(ctx)
	return errtrace.Wrap(err)
}
