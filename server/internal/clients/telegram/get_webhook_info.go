package telegram

import (
	"context"

	"braces.dev/errtrace"
)

type getWebhookInfoRes struct {
	URL string `json:"url"`
}

func (c *Client) WebhookURL(ctx context.Context) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	response, err := c.httpClient.
		Get("/bot%s/getWebhookInfo", c.cfg.Token).
		Execute(ctx)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return "", errtrace.Wrap(requestError(err))
	}
	defer response.Body.Close()

	info, err := decodeResponse[getWebhookInfoRes](response)
	if err != nil {
		return "", errtrace.Wrap(err)
	}

	return info.URL, nil
}
