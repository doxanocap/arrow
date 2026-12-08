package worker

import (
	"context"

	"braces.dev/errtrace"
)

// ProvidersService is the part of providers.Service the job uses.
type ProvidersService interface {
	PollTelegram(ctx context.Context) error
}

type TelegramPollJob struct {
	service ProvidersService
}

func NewTelegramPollJob(service ProvidersService) *TelegramPollJob {
	return &TelegramPollJob{service: service}
}

func (j *TelegramPollJob) Name() string {
	return "telegram_poll"
}

func (j *TelegramPollJob) Run(ctx context.Context) error {
	err := j.service.PollTelegram(ctx)
	if err != nil {
		return errtrace.Wrap(err)
	}

	return nil
}
