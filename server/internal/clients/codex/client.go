package codex

import (
	"context"

	"braces.dev/errtrace"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/clients/codex/base"
	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
)

// Client is returned even when Codex is unavailable: New reports why, and
// every call then returns the same error so the engine keeps running.
type Client struct {
	base     *base.Client
	err      error
	template templates.Template
}

func New(ctx context.Context, cfg config.Codex, template templates.Template) (*Client, error) {
	client := &Client{template: template}
	client.base, client.err = check(ctx, cfg)
	return client, client.err
}

// check starts the shared daemon when needed and verifies that it answers.
func check(ctx context.Context, cfg config.Codex) (*base.Client, error) {
	client, err := base.New(ctx, cfg.Binary, cfg.RequestTimeout)
	if err != nil {
		return nil, errtrace.Errorf("Codex is unavailable: %w", err)
	}
	if err := client.Ping(ctx); err != nil {
		return nil, errtrace.Errorf("Codex is unavailable: %w", err)
	}
	return client, nil
}

// Available reports whether the startup check passed.
func (c *Client) Available() bool { return c.err == nil }

// PrepareSession resumes the session with the current master instruction or starts a new one.
func (c *Client) PrepareSession(ctx context.Context, session *string, cwd string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	if session != nil {
		return c.base.Resume(ctx, *session, cwd, c.template.Master.InstructionPrompt)
	}
	return c.base.Start(ctx, cwd, c.template.Master.InstructionPrompt)
}

func (c *Client) ListThreads(ctx context.Context, cwd, cursor string) (dto.ThreadPage, error) {
	if c.err != nil {
		return dto.ThreadPage{}, c.err
	}
	return c.base.ListThreads(ctx, cwd, cursor)
}

// Notify queues a formatted Arrow message for the recipient's session.
func (c *Client) Notify(ctx context.Context, recipient entity.Agent, text string) (entity.DeliveryResult, error) {
	if c.err != nil {
		return entity.DeliveryResult{Status: types.DeliveryRejected}, c.err
	}
	return c.base.Queue(ctx, lo.FromPtr(recipient.Session()), text)
}
