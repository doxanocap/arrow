package worker

import "context"

type TelegramProcessor interface {
	ProcessTelegram(ctx context.Context) error
}
