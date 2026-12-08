package base

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// Client uses the same local Codex daemon as the CLI queue.
type Client struct {
	binary     string
	timeout    time.Duration
	socketPath string
}

func New(ctx context.Context, binary string, timeout time.Duration) (*Client, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	daemon, err := readDaemon(ctx, binary)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	if daemon.Status != "running" {
		cmd := exec.CommandContext(ctx, binary, "app-server", "daemon", "start")
		if err := cmd.Run(); err != nil {
			return nil, errtrace.Errorf("start Codex daemon: %w", err)
		}

		daemon, err = readDaemon(ctx, binary)
		if err != nil {
			return nil, errtrace.Wrap(err)
		}
	}

	if daemon.Status != "running" || !filepath.IsAbs(daemon.SocketPath) {
		return nil, errtrace.New("Codex daemon is missing a local control socket")
	}

	return &Client{
		binary:     binary,
		timeout:    timeout,
		socketPath: daemon.SocketPath,
	}, nil
}

type daemonInfo struct {
	Status     string `json:"status"`
	SocketPath string `json:"socketPath"`
}

func readDaemon(ctx context.Context, binary string) (daemonInfo, error) {
	cmd := exec.CommandContext(ctx, binary, "app-server", "daemon", "version")
	output, err := cmd.Output()
	if err != nil {
		return daemonInfo{}, errtrace.Errorf("read Codex daemon status: %w", err)
	}

	var daemon daemonInfo
	if err := json.Unmarshal(output, &daemon); err != nil {
		return daemonInfo{}, errtrace.Wrap(err)
	}
	return daemon, nil
}

type rpcNotification struct {
	Method string `json:"method"`
}

type rpcRequest struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	ID     *int            `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func (c *rpcConn) send(method string, params any) (int, error) {
	c.nextID++
	request := rpcRequest{
		ID:     c.nextID,
		Method: method,
		Params: params,
	}
	if err := c.writeRPC(request); err != nil {
		return 0, errtrace.Wrap(err)
	}
	return request.ID, nil
}

func (c *rpcConn) call(method string, params, result any) error {
	id, err := c.send(method, params)
	if err != nil {
		return errtrace.Wrap(err)
	}
	for {
		response, err := c.readRPC()
		if err != nil {
			return errtrace.Wrap(err)
		}
		if response.matches(id) {
			return errtrace.Wrap(response.decode(method, result))
		}
	}
}

func (r rpcResponse) matches(id int) bool {
	return r.Method == "" && r.ID != nil && *r.ID == id
}

func (r rpcResponse) decode(method string, result any) error {
	if r.Error != nil {
		if method == "thread/resume" && r.Error.Code == -32600 &&
			strings.HasPrefix(r.Error.Message, "no rollout found for thread id ") {
			return errtrace.Wrap(errs.ErrEntityNotFound)
		}
		if strings.Contains(r.Error.Message, "already has an active writer") {
			return errtrace.Errorf("Codex %s: thread already has an active writer: %w", method, errs.ErrDeliveryRejected)
		}
		return errtrace.Errorf("Codex %s failed (RPC %d): %w", method, r.Error.Code, errs.ErrDeliveryRejected)
	}
	if len(r.Result) == 0 {
		return errtrace.Wrap(errs.ErrDeliveryUnknown)
	}
	if result == nil {
		return nil
	}
	return errtrace.Wrap(json.Unmarshal(r.Result, result))
}

// Ping checks that the daemon socket accepts a connection and answers the
// initialize handshake, not only that the daemon reports itself running.
func (c *Client) Ping(ctx context.Context) error {
	rpc, err := c.openRPC(ctx)
	if err != nil {
		return errtrace.Wrap(err)
	}
	rpc.close()
	return nil
}
