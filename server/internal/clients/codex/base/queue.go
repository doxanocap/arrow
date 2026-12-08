package base

import (
	"bytes"
	"context"
	"log/slog"
	"os/exec"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// Queue submits a notice and asks Codex to resume the recipient's session.
func (c *Client) Queue(ctx context.Context, sessionID, notice string) (entity.DeliveryResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.binary, "queue", "--resume",
		"--remote", "unix://"+c.socketPath, "--thread", sessionID, "--message", notice,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return entity.DeliveryResult{Status: types.DeliveryRejected, Code: "cli_not_started"}, errtrace.Wrap(err)
	}
	if err := cmd.Wait(); err != nil {
		return entity.DeliveryResult{Status: types.DeliveryUnknown, Code: "cli_failed_after_start"}, errtrace.Wrap(err)
	}
	if bytes.Contains(stderr.Bytes(), []byte("but could not resume thread")) {
		slog.WarnContext(ctx, "Codex queued the message but could not resume the thread", "thread_id", sessionID)
		return entity.DeliveryResult{Status: types.DeliveryQueued, Code: "cli_resume_failed"}, nil
	}

	return entity.DeliveryResult{Status: types.DeliveryQueued}, nil
}
