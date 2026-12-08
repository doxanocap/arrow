package base

import (
	"context"
	"encoding/json"
	"fmt"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

type startThreadParams struct {
	CWD                   string `json:"cwd"`
	DeveloperInstructions string `json:"developerInstructions"`
}

// Start creates a thread and waits for its first turn to complete.
func (c *Client) Start(ctx context.Context, cwd, instructions string) (string, error) {
	rpc, err := c.openRPC(ctx)
	if err != nil {
		return "", errtrace.Wrap(err)
	}
	defer rpc.close()

	threadID, err := rpc.thread("thread/start", startThreadParams{
		CWD:                   cwd,
		DeveloperInstructions: instructions,
	})
	if err != nil {
		return "", errtrace.Wrap(err)
	}
	if err := rpc.runInitialTurn(threadID); err != nil {
		return "", errtrace.Wrap(err)
	}
	return threadID, nil
}

type startTurnParams struct {
	ThreadID string      `json:"threadId"`
	Input    []turnInput `json:"input"`
}

type turnInput struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type turnResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type completedTurn struct {
	ThreadID string     `json:"threadId"`
	Turn     turnResult `json:"turn"`
}

func (c *rpcConn) runInitialTurn(threadID string) error {
	const (
		method = "turn/start"
		prompt = "Инициализация мастера Arrow. Ответь только READY. Не вызывай инструменты."
	)
	id, err := c.send(method, startTurnParams{
		ThreadID: threadID,
		Input: []turnInput{{
			Type: "text",
			Text: prompt,
		}},
	})
	if err != nil {
		return errtrace.Wrap(err)
	}

	// Completion may arrive before the response to turn/start.
	var started struct {
		Turn turnResult `json:"turn"`
	}
	var completed turnResult
	for started.Turn.ID == "" || completed.ID != started.Turn.ID {
		event, err := c.readRPC()
		if err != nil {
			return errtrace.Wrap(err)
		}

		switch {
		case event.matches(id):
			if err := event.decode(method, &started); err != nil {
				return errtrace.Wrap(err)
			}
			if started.Turn.ID == "" {
				return errtrace.New("Codex initial turn ID is missing")
			}
		case event.Method == "turn/completed" && event.ID == nil:
			var notification completedTurn
			if err := json.Unmarshal(event.Params, &notification); err != nil {
				return errtrace.Wrap(err)
			}
			if notification.ThreadID == threadID {
				completed = notification.Turn
			}
		}
	}
	if completed.Status != "completed" {
		return errtrace.Wrap(fmt.Errorf("Codex initial turn returned %q: %w", completed.Status, errs.ErrDeliveryRejected))
	}
	return nil
}
