package telegram

import "context"

type Service interface {
	JobPollTelegram(ctx context.Context) error
}
