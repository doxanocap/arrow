package claude

import (
	"bytes"
	"context"
	"os/exec"

	"braces.dev/errtrace"
	"github.com/google/uuid"
)

// PrepareSession keeps an existing session: Claude has no daemon to resume it in.
// Without one it creates a session whose first turn is the master instruction.
func (c *Client) PrepareSession(ctx context.Context, session *string, cwd string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	if session != nil {
		return *session, nil
	}

	id := uuid.NewString()
	cmd := exec.CommandContext(ctx, c.binary, "-p", "--session-id", id, "--allowedTools", arrowTools, "--", c.template.Master.InstructionPrompt)
	cmd.Dir = cwd
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", errtrace.Errorf("create Claude session: %w: %s", err, stderr.String())
	}

	return id, nil
}
