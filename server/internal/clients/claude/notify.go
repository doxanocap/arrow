package claude

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"braces.dev/errtrace"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

const socketTimeout = time.Second

type socketReq struct {
	Type    string `json:"type"`
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
}

// Available is false only while Arrow is waking the closed session and its
// process has not appeared in the registry yet. A running headless turn has
// its own registry entry and socket, so messages reach it mid-turn. After an
// engine restart the waking mark is gone, and a surviving turn is found the
// same way through the registry.
func (c *Client) Available(sessionID string) bool {
	if c.err != nil {
		return false
	}
	if _, ok := c.liveSocket(sessionID); ok {
		return true
	}
	return !c.waking.Contains(sessionID)
}

// Notify writes to the inbox of a running session or wakes a closed one with
// `claude -p --resume`. Claude does not lock a session, so a running process
// is never resumed a second time.
func (c *Client) Notify(ctx context.Context, recipient entity.Agent, text string) (entity.DeliveryResult, error) {
	if c.err != nil {
		return entity.DeliveryResult{Status: types.DeliveryRejected}, c.err
	}
	sessionID := lo.FromPtr(recipient.Session())
	if socket, ok := c.liveSocket(sessionID); ok {
		return c.writeSocket(ctx, socket, text)
	}
	return c.wake(ctx, sessionID, recipient.CWD(), text)
}

// writeSocket sends one message. The inbox returns no receipt.
func (c *Client) writeSocket(ctx context.Context, socket, text string) (entity.DeliveryResult, error) {
	ctx, cancel := context.WithTimeout(ctx, socketTimeout)
	defer cancel()

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socket)
	if err != nil {
		return entity.DeliveryResult{Status: types.DeliveryRejected}, errtrace.Wrap(err)
	}
	defer conn.Close()

	deadline, _ := ctx.Deadline()
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return entity.DeliveryResult{Status: types.DeliveryRejected}, errtrace.Wrap(err)
	}

	request := socketReq{Type: "user"}
	request.Message.Role = "user"
	request.Message.Content = text
	err = json.NewEncoder(conn).Encode(request)

	return entity.DeliveryResult{Status: types.DeliveryUnknown}, errtrace.Wrap(err)
}

// wake runs one headless turn of a closed session in its project directory.
// The turn may last minutes, so the process is not awaited here. It runs in
// its own session (setsid): launchd stops the engine by killing its process
// group, and the turn must survive an engine restart. Its stderr goes to a
// file, not a pipe that would break when the engine exits.
func (c *Client) wake(ctx context.Context, sessionID string, cwd *types.CWD, text string) (entity.DeliveryResult, error) {
	rejected := entity.DeliveryResult{Status: types.DeliveryRejected}
	if cwd == nil {
		return rejected, errtrace.New("Claude agent has no cwd to resume its session")
	}

	if waking, _ := c.waking.ContainsOrAdd(sessionID, struct{}{}); waking {
		return rejected, errtrace.New("Claude session is already waking")
	}

	logPath := filepath.Join(os.TempDir(), "arrow-claude-"+sessionID+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		c.waking.Remove(sessionID)
		return rejected, errtrace.Wrap(err)
	}

	cmd := exec.Command(c.binary, "-p", "--resume", sessionID, "--allowedTools", arrowTools, "--", text)
	cmd.Dir = cwd.String()
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	logFile.Close()
	if err != nil {
		c.waking.Remove(sessionID)
		return rejected, errtrace.Wrap(err)
	}

	go func() {
		defer c.waking.Remove(sessionID)
		if err := cmd.Wait(); err != nil {
			slog.ErrorContext(context.WithoutCancel(ctx), "Claude headless turn failed",
				"session_id", sessionID, "error", err, "stderr_file", logPath)
		}
	}()

	return entity.DeliveryResult{Status: types.DeliveryQueued}, nil
}
