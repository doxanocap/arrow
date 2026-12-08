package base

import (
	"context"
	"errors"
	"net"
	"net/url"

	"braces.dev/errtrace"
	"golang.org/x/net/websocket"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/versions"
)

type rpcConn struct {
	conn   *websocket.Conn
	cancel context.CancelFunc
	nextID int
}

// A connection is scoped to one operation so Arrow does not leave an
// unread subscription to turn events on the shared daemon.
func (c *Client) openRPC(ctx context.Context) (*rpcConn, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", c.socketPath)
	if err != nil {
		cancel()
		return nil, errtrace.Errorf("connect to Codex daemon: %w", err)
	}

	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		cancel()
		conn.Close()
		return nil, errtrace.Wrap(err)
	}
	context.AfterFunc(ctx, func() { _ = conn.Close() })

	socket, err := websocket.NewClient(&websocket.Config{
		Location: &url.URL{Scheme: "ws", Host: "localhost", Path: "/"},
		Origin:   &url.URL{Scheme: "http", Host: "localhost"},
		Version:  websocket.ProtocolVersionHybi13,
	}, conn)
	if err != nil {
		cancel()
		return nil, errtrace.Errorf("open Codex daemon WebSocket: %w", err)
	}
	socket.MaxPayloadBytes = 16 << 20

	rpc := &rpcConn{conn: socket, cancel: cancel}
	if err := rpc.initialize(); err != nil {
		rpc.close()
		return nil, errtrace.Wrap(err)
	}
	return rpc, nil
}

func (c *rpcConn) initialize() error {
	params := struct {
		ClientInfo clientInfo `json:"clientInfo"`
	}{
		ClientInfo: clientInfo{Name: "arrow", Version: versions.Version},
	}
	if err := c.call("initialize", params, nil); err != nil {
		return errtrace.Wrap(err)
	}
	return c.writeRPC(rpcNotification{Method: "initialized"})
}

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (c *rpcConn) writeRPC(message any) error {
	if err := websocket.JSON.Send(c.conn, message); err != nil {
		return errtrace.Wrap(errors.Join(errs.ErrDeliveryUnknown, err))
	}
	return nil
}

func (c *rpcConn) readRPC() (rpcResponse, error) {
	var response rpcResponse
	if err := websocket.JSON.Receive(c.conn, &response); err != nil {
		return rpcResponse{}, errtrace.Wrap(errors.Join(errs.ErrDeliveryUnknown, err))
	}
	return response, nil
}

func (c *rpcConn) close() {
	_ = c.conn.Close()
	c.cancel()
}
