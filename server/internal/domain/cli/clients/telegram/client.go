// Package telegram is the Bot API subset the CLI needs to connect a bot:
// check the token, find the owner's first message and greet them.
package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

const responseBodyLimit = 1 << 20

var (
	ErrToken        = errors.New("the token does not look like a BotFather token")
	ErrUnauthorized = errors.New("Telegram did not accept the token")
	ErrConflict     = errors.New("another process or a webhook already reads this bot")
	ErrUnavailable  = errors.New("Telegram is not available")

	tokenFormat = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
)

type Client struct {
	base string
	http *http.Client
}

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		From *User `json:"from"`
		Chat struct {
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
}

// New validates the token shape; the token itself never appears in errors.
func New(host, token string, timeout time.Duration) (*Client, error) {
	if !tokenFormat.MatchString(token) {
		return nil, ErrToken
	}
	if host == "" {
		host = "https://api.telegram.org"
	}
	return &Client{base: host + "/bot" + token + "/", http: &http.Client{Timeout: timeout}}, nil
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var me User
	return me, c.call(ctx, "getMe", nil, &me)
}

// Updates returns pending messages without waiting; offset -1 reads only the latest.
func (c *Client) Updates(ctx context.Context, offset int64) ([]Update, error) {
	query := url.Values{
		"offset":          {strconv.FormatInt(offset, 10)},
		"timeout":         {"0"},
		"allowed_updates": {`["message"]`},
	}
	var updates []Update
	return updates, c.call(ctx, "getUpdates", query, &updates)
}

func (c *Client) Send(ctx context.Context, chatID int64, text string) error {
	query := url.Values{"chat_id": {strconv.FormatInt(chatID, 10)}, "text": {text}}
	return c.call(ctx, "sendMessage", query, nil)
}

func (c *Client) call(ctx context.Context, method string, query url.Values, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+method, nil)
	if err != nil {
		return ErrUnavailable
	}
	request.URL.RawQuery = query.Encode()
	response, err := c.http.Do(request)
	if err != nil {
		// url.Error carries the request URL, which contains the token.
		return ErrUnavailable
	}
	defer response.Body.Close()

	var body struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, responseBodyLimit)).Decode(&body); err != nil {
		return ErrUnavailable
	}
	switch {
	case body.OK:
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(body.Result, out); err != nil {
			return ErrUnavailable
		}
		return nil
	case body.ErrorCode == http.StatusUnauthorized || body.ErrorCode == http.StatusNotFound:
		return ErrUnauthorized
	case body.ErrorCode == http.StatusConflict:
		return ErrConflict
	default:
		return fmt.Errorf("Telegram %d: %s", body.ErrorCode, body.Description)
	}
}
