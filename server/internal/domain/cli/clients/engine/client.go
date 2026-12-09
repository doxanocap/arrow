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

// New builds a client for the engine at address; redirects are never followed.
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

// SetIdentity sets the session key and client version sent with every call.
func (c *Client) SetIdentity(sessionKey, version string) {
	c.session, c.version = sessionKey, version
}

// ForSession returns a client that sends another session key and keeps this one.
func (c *Client) ForSession(sessionKey string) *Client {
	next := *c
	next.session = sessionKey
	return &next
}

// actor is the route group of the current identity: the owner's window acts
// as the user agent under /user, agent sessions under /agent.
func (c *Client) actor() string {
	if strings.HasPrefix(c.session, "owner=") {
		return "/user"
	}
	return "/agent"
}

// Close drops idle connections.
func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

// Agents lists the public agent registry.
func (c *Client) Agents(ctx context.Context) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/agents", nil, nil, http.StatusOK, false)
}

// OwnerAgents reads the full registry (harness, description, folder). The
// engine answers only the owner window; others get 403.
func (c *Client) OwnerAgents(ctx context.Context) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+"/user/agents", nil, nil, http.StatusOK)
}

// CurrentAgent returns the agent of the current session.
func (c *Client) CurrentAgent(ctx context.Context) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+c.actor()+"/agents/me", nil, nil, http.StatusOK)
}

// AgentMessages lists messages sent or received by one agent.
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

// Register needs the key of the session being registered (ForSession); the
// session need not be in the registry yet.
func (c *Client) Register(ctx context.Context, in RegisterRequest) (Result, error) {
	return c.agentRequest(ctx, http.MethodPost, apiPrefix+"/agent/agents", nil, in, http.StatusCreated)
}

// UpdateAgent changes an agent with an agent session key.
func (c *Client) UpdateAgent(ctx context.Context, key string, in UpdateAgentRequest) (Result, error) {
	path := apiPrefix + "/agent/agents/" + url.PathEscape(key)
	return c.agentRequest(ctx, http.MethodPatch, path, nil, in, http.StatusOK)
}

// OwnerUpdateAgent changes an agent with the owner key (the window, arrow master).
func (c *Client) OwnerUpdateAgent(ctx context.Context, key string, in UpdateAgentRequest) (Result, error) {
	path := apiPrefix + "/user/agents/" + url.PathEscape(key)
	return c.agentRequest(ctx, http.MethodPatch, path, nil, in, http.StatusOK)
}

// Send stores a message for one or more recipients.
func (c *Client) Send(ctx context.Context, in SendRequest) (Result, error) {
	return c.agentRequest(ctx, http.MethodPost, apiPrefix+c.actor()+"/messages/send", nil, in, http.StatusOK)
}

// Inbox lists messages waiting for the current agent.
func (c *Client) Inbox(ctx context.Context, page Page) (Result, error) {
	return c.agentRequest(ctx, http.MethodGet, apiPrefix+c.actor()+"/messages/inbox", pageQuery(page), nil, http.StatusOK)
}

// History lists the exchange between the current agent and another one.
func (c *Client) History(ctx context.Context, agentID string, page Page) (Result, error) {
	path := apiPrefix + c.actor() + "/messages/history/" + url.PathEscape(agentID)

	return c.agentRequest(ctx, http.MethodGet, path, pageQuery(page), nil, http.StatusOK)
}

// Ack confirms a reply to the current agent's request.
func (c *Client) Ack(ctx context.Context, messageID string) (Result, error) {
	path := apiPrefix + c.actor() + "/messages/" + url.PathEscape(messageID) + "/ack"

	return c.agentRequest(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent)
}

// Take marks a request as taken by the current agent.
func (c *Client) Take(ctx context.Context, messageID string) (Result, error) {
	path := apiPrefix + c.actor() + "/messages/" + url.PathEscape(messageID) + "/take"
	return c.agentRequest(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent)
}

// CloseRequest closes an overdue request on the owner's behalf.
func (c *Client) CloseRequest(ctx context.Context, messageID string) (Result, error) {
	path := apiPrefix + "/user/messages/" + url.PathEscape(messageID) + "/close"
	return c.agentRequest(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent)
}

// Threads lists Codex threads of a folder.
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

// Timeouts lists requests that ran past their deadline.
func (c *Client) Timeouts(ctx context.Context, page Page) (Result, error) {
	return c.request(ctx, http.MethodGet, apiPrefix+"/timeouts", pageQuery(page), nil, http.StatusOK, false)
}

// pageQuery turns a page into limit and after parameters.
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

// request sends one API call with no retry, bounded response and body cleanup;
// it never logs headers or payloads. Every failure is an *Error whose Dispatched flag
// says whether the request may have reached the engine.
func (c *Client) request(
	ctx context.Context,
	method, path string,
	query url.Values,
	in any,
	expectedStatus int,
	withSession bool,
) (Result, error) {
	body, err := encodeBody(in)
	if err != nil {
		return Result{}, err
	}

	request, err := c.newRequest(ctx, method, path, query, body)
	if err != nil {
		return Result{}, err
	}

	requestID, err := newRequestID()
	if err != nil {
		return Result{}, err
	}
	c.setHeaders(request, requestID, withSession)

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

	return readResponse(response, requestID, expectedStatus)
}

func encodeBody(in any) (io.Reader, error) {
	if in == nil {
		return nil, nil
	}

	encoded, err := json.Marshal(in)
	if err != nil || len(encoded) > MaxRequestBody {
		return nil, &Error{
			Kind:    "input_error",
			Message: "request cannot be encoded within the 64 KiB body limit",
			cause:   err,
		}
	}

	return bytes.NewReader(encoded), nil
}

// newRequest builds the HTTP request for path under the engine's base URL.
func (c *Client) newRequest(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	endpoint := *c.base
	joined := strings.TrimRight(endpoint.EscapedPath(), "/") + path
	decoded, err := url.PathUnescape(joined)
	if err != nil {
		return nil, &Error{
			Kind:    "config_error",
			Message: "invalid engine URL path",
			cause:   err,
		}
	}
	endpoint.Path, endpoint.RawPath = decoded, joined
	endpoint.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return nil, &Error{
			Kind:    "input_error",
			Message: "cannot construct engine request",
			cause:   err,
		}
	}

	// Do not provide a replayable body for a mutation request.
	if method == http.MethodPost {
		request.GetBody = nil
	}

	return request, nil
}

func newRequestID() (string, error) {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", &Error{
			Kind:    "request_error",
			Message: "cannot create request ID",
			cause:   err,
		}
	}

	return hex.EncodeToString(randomID[:]), nil
}

func (c *Client) setHeaders(request *http.Request, requestID string, withSession bool) {
	request.Header.Set("X-Client-Type", "cli")
	request.Header.Set("X-Client-Version", c.version)
	if withSession {
		request.Header.Set("X-Session-Key", c.session)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", requestID)
}

// readResponse reads and checks the response. The engine's own request ID
// replaces the client's when it sends one.
func readResponse(response *http.Response, requestID string, expectedStatus int) (Result, error) {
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
		return Result{}, statusError(response.StatusCode, requestID, raw)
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

// statusError turns an unexpected HTTP status into an Error, using the public
// message and request ID from the engine's JSON body when it has them.
func statusError(status int, requestID string, raw []byte) *Error {
	var public struct {
		Message     string `json:"message"`
		RequestID   string `json:"request_id"`
		PublicError string `json:"public_error"`
	}

	message := http.StatusText(status)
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

	return &Error{
		Kind:        "http_error",
		Message:     message,
		StatusCode:  status,
		RequestID:   requestID,
		PublicError: public.PublicError,
		Dispatched:  true,
	}
}
