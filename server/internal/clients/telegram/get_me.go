package telegram

import (
	"context"

	"braces.dev/errtrace"
)

type User struct {
	ID    int64 `json:"id"`
	IsBot bool  `json:"is_bot"`
}

func (c *Client) GetMe(ctx context.Context) (User, error) {
	if c.err != nil {
		return User{}, c.err
	}
	response, err := c.httpClient.
		Get("/bot%s/getMe", c.cfg.Token).
		Execute(ctx)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return User{}, errtrace.Wrap(requestError(err))
	}
	defer response.Body.Close()

	return decodeResponse[User](response)
}
