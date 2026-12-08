package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// chunkSize keeps every part well under Telegram's message limit.
const chunkSize = 1900

type replyParameters struct {
	MessageID                int64 `json:"message_id"`
	AllowSendingWithoutReply bool  `json:"allow_sending_without_reply"`
}

type sendRichMessageReq struct {
	ChatID          int64            `json:"chat_id"`
	ReplyParameters *replyParameters `json:"reply_parameters,omitempty"`
	RichMessage     struct {
		Markdown string `json:"markdown"`
	} `json:"rich_message"`
}

type sendMessageRes struct {
	ID int64 `json:"message_id"`
}

// Send is the only way to write to Telegram. It sends Markdown, split into
// parts of chunkSize characters; the first part replies to replyTo when it is
// positive. It returns the ID of the first part, the one a reply will point to.
func (c *Client) Send(ctx context.Context, chatID, replyTo int64, text string) (int64, error) {
	var first int64
	characters := []rune(text)
	for len(characters) > 0 {
		end := min(len(characters), chunkSize)
		messageID, err := c.sendRichMessage(ctx, chatID, replyTo, string(characters[:end]))
		if err != nil {
			return first, errtrace.Wrap(err)
		}
		if first == 0 {
			first = messageID
			replyTo = 0
		}
		characters = characters[end:]
	}

	return first, nil
}

func (c *Client) sendRichMessage(ctx context.Context, chatID, replyTo int64, text string) (int64, error) {
	request := sendRichMessageReq{ChatID: chatID}
	if replyTo > 0 {
		request.ReplyParameters = &replyParameters{MessageID: replyTo, AllowSendingWithoutReply: true}
	}
	request.RichMessage.Markdown = text

	body, err := json.Marshal(&request)
	if err != nil {
		return 0, errtrace.Wrap(err)
	}

	return c.post(ctx, "sendRichMessage", bytes.NewReader(body))
}

func (c *Client) post(ctx context.Context, method string, body io.Reader) (int64, error) {
	if c.err != nil {
		return 0, c.err
	}
	response, err := c.httpClient.
		Post("/bot%s/%s", c.cfg.Token, method).
		SetRequestBody(body).
		Execute(ctx)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return 0, errtrace.Wrap(requestError(err))
	}
	defer response.Body.Close()

	message, err := decodeResponse[sendMessageRes](response)
	if err != nil {
		return 0, errtrace.Wrap(err)
	}
	if message.ID <= 0 {
		return 0, errtrace.Wrap(errs.ErrDeliveryUnknown)
	}

	return message.ID, nil
}
