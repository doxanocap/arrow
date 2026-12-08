package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/httpc"
)

// Client is returned even when Telegram is off or misconfigured: New reports
// why, and every call then returns the same error. It marks the delivery
// rejected, so the message stays waiting for a working Telegram.
type Client struct {
	httpClient *httpc.Client
	cfg        config.Telegram
	err        error
}

func New(cfg config.Telegram) (*Client, error) {
	client := &Client{cfg: cfg}
	client.httpClient, client.err = check(cfg)
	if client.err != nil {
		client.err = errors.Join(errs.ErrDeliveryRejected, client.err)
	}
	return client, client.err
}

func check(cfg config.Telegram) (*httpc.Client, error) {
	if !cfg.Enabled() {
		return nil, errtrace.New("Telegram is not connected")
	}
	if strings.ContainsAny(cfg.Token, "/?# \t\r\n") {
		return nil, errtrace.New("invalid Telegram token")
	}
	if cfg.PollTimeout < time.Second || cfg.PollTimeout%time.Second != 0 || cfg.RequestTimeout <= cfg.PollTimeout {
		return nil, errtrace.New("Telegram poll timeout must be positive whole seconds and less than request timeout")
	}

	transport, err := httpc.New(cfg.Host, httpc.WithTimeout(cfg.RequestTimeout))
	return transport, errtrace.Wrap(err)
}

// requestError preserves cancellation without exposing Telegram URLs or tokens.
func requestError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return errors.Join(errs.ErrDeliveryUnknown, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return errors.Join(errs.ErrDeliveryUnknown, context.DeadlineExceeded)
	default:
		return errs.ErrDeliveryUnknown
	}
}

// apiResponse follows the common Telegram Bot API response envelope.
type apiResponse[T any] struct {
	OK         bool `json:"ok"`
	Result     *T   `json:"result"`
	ErrorCode  int  `json:"error_code"`
	Parameters struct {
		RetryAfter int64 `json:"retry_after"`
	} `json:"parameters"`
}

// decodeResponse keeps Telegram's shared wire contract in one place.
// The caller owns response.Body. Response text and URLs never enter errors.
func decodeResponse[T any](response *http.Response) (T, error) {
	var (
		result apiResponse[T]
		empty  T
	)
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return empty, errtrace.Errorf("%w: cannot decode Telegram response, HTTP %d", errs.ErrDeliveryUnknown, response.StatusCode)
	}

	if response.StatusCode >= http.StatusInternalServerError || result.ErrorCode >= 500 ||
		(!result.OK && result.ErrorCode == 0) {
		return empty, errtrace.Errorf("%w: Telegram HTTP %d", errs.ErrDeliveryUnknown, response.StatusCode)
	}

	if !result.OK {
		return empty, errtrace.Errorf(
			"%w: Telegram HTTP %d, code %d, retry_after %d seconds",
			errs.ErrDeliveryRejected,
			response.StatusCode,
			result.ErrorCode,
			result.Parameters.RetryAfter,
		)
	}

	if response.StatusCode != http.StatusOK || result.Result == nil {
		return empty, errtrace.Errorf("%w: invalid Telegram response, HTTP %d", errs.ErrDeliveryUnknown, response.StatusCode)
	}

	return *result.Result, nil
}
