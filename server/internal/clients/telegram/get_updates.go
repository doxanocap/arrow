package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"braces.dev/errtrace"
)

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Message struct {
	ID             int64    `json:"message_id"`
	From           *User    `json:"from"`
	Chat           Chat     `json:"chat"`
	Text           string   `json:"text"`
	ReplyToMessage *Message `json:"reply_to_message"`
}

type Update struct {
	ID      int64    `json:"update_id"`
	Message *Message `json:"message"`
}

// Validate accepts a private text message from the configured owner.
func (u Update) Validate(ownerID int64) bool {
	message := u.Message

	return message != nil && message.From != nil &&
		!message.From.IsBot && message.From.ID == ownerID &&
		message.Chat.Type == "private" && message.Chat.ID == ownerID &&
		message.Text != ""
}

// IsAgents reports whether a validated message contains the agents command.
func (u Update) IsAgents() bool {
	return strings.TrimSpace(u.Message.Text) == "/agents"
}

// IsSteer reports whether a validated message starts with the steer command.
func (u Update) IsSteer() bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(u.Message.Text), "/steer")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsSpace(first)
}

type getUpdatesReq struct {
	Offset         int64    `json:"offset"`
	Timeout        int64    `json:"timeout"`
	AllowedUpdates []string `json:"allowed_updates"`
}

func newGetUpdatesReq(offset int64, timeout time.Duration) (io.Reader, error) {
	enc, err := json.Marshal(&getUpdatesReq{
		Offset:         offset,
		Timeout:        int64(timeout / time.Second),
		AllowedUpdates: []string{"message"},
	})
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	return bytes.NewBuffer(enc), nil
}

// GetUpdates performs one long poll; the caller owns and persists the offset.
func (c *Client) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	if c.err != nil {
		return nil, c.err
	}
	body, err := newGetUpdatesReq(offset, c.cfg.PollTimeout)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	response, err := c.httpClient.
		Post("/bot%s/getUpdates", c.cfg.Token).
		SetRequestBody(body).
		Execute(ctx)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return nil, errtrace.Wrap(requestError(err))
	}
	defer response.Body.Close()

	return decodeResponse[[]Update](response)
}
