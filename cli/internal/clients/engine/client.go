package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	MaxRequestBody    = 64 << 10
	responseBodyLimit = 32 << 20
	apiPrefix         = "/api/v1"
)

type Client struct {
	base *url.URL

	session, version string
	http             *http.Client
}

func New(address string, timeout time.Duration) (*Client, error) {
	base, err := url.Parse(address)
	if err != nil || base.Host == "" || base.User != nil || base.RawQuery != "" ||
		base.Fragment != "" || base.Opaque != "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, &Error{Kind: "config_error", Message: "engine URL must be http(s), without credentials, query or fragment"}
	}
	if timeout <= 0 {
		return nil, &Error{Kind: "config_error", Message: "a positive timeout is required"}
	}

	return &Client{
		base: base,
		http: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) SetIdentity(sessionKey, version string) {
	c.session, c.version = sessionKey, version
}

// ForSession returns a client that sends another session key and keeps this one.
func (c *Client) ForSession(sessionKey string) *Client {
	next := *c
	next.session = sessionKey
	return &next
}

func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

func (c *Client) Agents(ctx context.Context) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/agents", nil, nil, http.StatusOK, false)
}

// OwnerAgents reads the full registry (harness, description, folder). The
// engine answers only the owner window; others get 403.
func (c *Client) OwnerAgents(ctx context.Context) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+"/private/agents", nil, nil, http.StatusOK)
}

func (c *Client) MasterPrompt(ctx context.Context) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/private/master-prompt", nil, nil, http.StatusOK, false)
}

func (c *Client) CurrentAgent(ctx context.Context) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+"/private/agents/me", nil, nil, http.StatusOK)
}

func (c *Client) AgentMessages(ctx context.Context, key string, page Page) (Result, error) {
	query := pageQuery(page)
	query.Set("agent_key", key)

	return c.request(ctx, http.MethodGet, apiPrefix+"/messages", query, nil, http.StatusOK, false)
}

// Feed lists every agent's messages, newest first.
func (c *Client) Feed(ctx context.Context, page Page) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/messages", pageQuery(page), nil, http.StatusOK, false)
}

// MessagesTo lists messages addressed to one agent, oldest first.
func (c *Client) MessagesTo(ctx context.Context, key string, page Page) (Result, error) {
	query := pageQuery(page)
	query.Set("to", key)

	return c.request(ctx, http.MethodGet, apiPrefix+"/messages", query, nil, http.StatusOK, false)
}

func (c *Client) RequestMessages(ctx context.Context, requestID string, page Page) (Result, error) {
	query := pageQuery(page)
	query.Set("request_id", requestID)

	return c.request(ctx, http.MethodGet, apiPrefix+"/messages", query, nil, http.StatusOK, false)
}

func (c *Client) Register(ctx context.Context, in RegisterRequest) (Result, error) {
	return c.request(ctx, http.MethodPost, apiPrefix+"/private/agents", nil, in, http.StatusCreated, false)
}

func (c *Client) UpdateAgent(ctx context.Context, key string, in UpdateAgentRequest) (Result, error) {
	path := apiPrefix + "/private/agents/" + url.PathEscape(key)
	return c.request(ctx, http.MethodPatch, path, nil, in, http.StatusOK, false)
}

func (c *Client) Send(ctx context.Context, in SendRequest) (Result, error) {
	return c.agentRequest(ctx, http.MethodPost, apiPrefix+"/private/messages/send", nil, in, http.StatusOK)
}

func (c *Client) Inbox(ctx context.Context, page Page) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+"/private/messages/inbox", pageQuery(page), nil, http.StatusOK)
}

func (c *Client) History(ctx context.Context, agentID string, page Page) (Result, error) {
	path := apiPrefix + "/private/messages/history/" + url.PathEscape(agentID)

	return c.agentRequest(ctx, http.MethodGet, path, pageQuery(page), nil, http.StatusOK)
}

func (c *Client) Ack(ctx context.Context, messageID string) (Result, error) {
	path := apiPrefix + "/private/messages/" + url.PathEscape(messageID) + "/ack"

	return c.agentRequest(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent)
}

func (c *Client) Take(ctx context.Context, messageID string) (Result, error) {
	path := apiPrefix + "/private/messages/" + url.PathEscape(messageID) + "/take"
	return c.agentRequest(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent)
}

func (c *Client) Threads(ctx context.Context, cwd, cursor string, refresh bool) (Result, error) {
	query := url.Values{"cwd": {cwd}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	if refresh {
		query.Set("refresh", "true")
	}
	return c.request(ctx, http.MethodGet, apiPrefix+"/providers/codex/threads", query, nil, http.StatusOK, false)
}

// Status reports built-in agents, Telegram and the last background failure.
func (c *Client) Status(ctx context.Context) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/status", nil, nil, http.StatusOK, false)
}

func (c *Client) Timeouts(ctx context.Context, page Page) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/timeouts", pageQuery(page), nil, http.StatusOK, false)
}

func pageQuery(page Page) url.Values {
	query := url.Values{"limit": {strconv.Itoa(page.Limit)}}
	if page.After != "" {
		query.Set("after", page.After)
	}
	return query
}

// Message routes require the current harness and session, resolved by engine.
func (c *Client) agentRequest(ctx context.Context, method, path string, query url.Values, in any, status int) (Result, error) {
	if c.session == "" {
		return Result{}, &Error{
			Kind:    "missing_session",
			Message: "The command needs the current Codex or Claude session",
		}
	}
	return c.request(ctx, method, path, query, in, status, true)
}

// request owns JSON encoding, the bounded response and body cleanup. It has no
// retry loop, does not follow redirects and never logs headers or payloads.
func (c *Client) request(
	ctx context.Context,
	method, path string,
	query url.Values,
	in any,
	expectedStatus int,
	withSession bool,
) (Result, error) {
	var body io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil || len(encoded) > MaxRequestBody {
			return Result{}, &Error{
				Kind:    "input_error",
				Message: "request cannot be encoded within the 64 KiB body limit",
				cause:   err,
			}
		}
		body = bytes.NewReader(encoded)
	}

	endpoint := *c.base
	joined := strings.TrimRight(endpoint.EscapedPath(), "/") + path
	decoded, err := url.PathUnescape(joined)
	if err != nil {
		return Result{}, &Error{
			Kind:    "config_error",
			Message: "invalid engine URL path",
			cause:   err,
		}
	}
	endpoint.Path, endpoint.RawPath = decoded, joined
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return Result{}, &Error{
			Kind:    "input_error",
			Message: "cannot construct engine request",
			cause:   err,
		}
	}

	// Do not provide a replayable body for a mutation request.
	if method == http.MethodPost {
		request.GetBody = nil
	}

	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return Result{}, &Error{
			Kind:    "request_error",
			Message: "cannot create request ID",
			cause:   err,
		}
	}

	requestID := hex.EncodeToString(randomID[:])
	request.Header.Set("X-Client-Type", "cli")
	request.Header.Set("X-Client-Version", c.version)
	if withSession {
		request.Header.Set("X-Session-Key", c.session)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", requestID)

	response, err := c.http.Do(request)
	if err != nil {
		if response != nil && response.Body != nil {
			err = errors.Join(err, response.Body.Close())
		}
		return Result{}, &Error{
			Kind:       "transport_error",
			Message:    "engine request failed or was cancelled",
			RequestID:  requestID,
			Dispatched: true,
			cause:      err,
		}
	}

	raw, readErr := io.ReadAll(io.LimitReader(response.Body, responseBodyLimit+1))
	closeErr := response.Body.Close()
	if value := response.Header.Get("X-Request-ID"); value != "" {
		requestID = value
	}
	if readErr != nil || closeErr != nil || len(raw) > responseBodyLimit {
		return Result{}, &Error{
			Kind:       "protocol_error",
			Message:    "engine response is incomplete or exceeds 32 MiB",
			StatusCode: response.StatusCode,
			RequestID:  requestID,
			Dispatched: true,
			cause:      errors.Join(readErr, closeErr),
		}
	}

	if response.StatusCode != expectedStatus {
		public := struct {
			Message     string `json:"message"`
			RequestID   string `json:"request_id"`
			PublicError string `json:"public_error"`
		}{}
		message := http.StatusText(response.StatusCode)
		if json.Unmarshal(raw, &public) == nil {
			if public.Message != "" {
				message = public.Message
			}
			if public.RequestID != "" {
				requestID = public.RequestID
			}
		}
		if message == "" {
			message = "unexpected engine HTTP status"
		}
		return Result{}, &Error{
			Kind:        "http_error",
			Message:     message,
			StatusCode:  response.StatusCode,
			RequestID:   requestID,
			PublicError: public.PublicError,
			Dispatched:  true,
		}
	}
	if expectedStatus != http.StatusNoContent && !json.Valid(raw) {
		return Result{}, &Error{
			Kind:       "protocol_error",
			Message:    "engine returned invalid JSON",
			StatusCode: response.StatusCode,
			RequestID:  requestID,
			Dispatched: true,
		}
	}

	return Result{
		Body:       raw,
		StatusCode: response.StatusCode,
		RequestID:  requestID,
	}, nil
}
