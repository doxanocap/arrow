package messages

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"braces.dev/errtrace"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

// PostMessage godoc
//
//	@Summary		Send a request, a note or a final response
//	@Description	Give to for a new message or reply_to for a final response. parent_uid links the new message to its source; a steer of up to 256 characters bypasses the queue.
//	@Tags			agent
//	@Param			X-Session-Key	header	string	true	"Session: codex=<session_key> or claude=<UUID>"
//	@Accept			json
//	@Produce		json
//	@Param			body				body		sendMessageReq	true	"Recipients, text and an optional timeout in seconds"
//	@Success		200					{object}	models.SendResult
//	@Failure		400,404,409,413,500	{object}	errs.HTTPError
//	@Router			/api/v1/agent/messages/send [post]
//	@Router			/api/v1/user/messages/send [post]
func (c *Controller) PostMessage() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		in, err := handlePostMessageIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		ctx := ectx.Request().Context()
		results, err := c.service.Send(ctx, ctxkey.Agent(ctx), in)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, new(models.SendResult).FromDTO(results))
	}
}

type sendMessageReq struct {
	To             []types.AgentKey `json:"to,omitempty" maxItems:"32" swaggertype:"array,string"`
	Text           string           `json:"text" maxLength:"16384" example:"Check the index"`
	TimeoutSeconds *int64           `json:"timeout_seconds,omitempty" minimum:"1" example:"600"`
	Steer          bool             `json:"steer,omitempty"`
	ParentUID      *uuid.UUID       `json:"parent_uid,omitempty" format:"uuid"`
	ReplyTo        *uuid.UUID       `json:"reply_to,omitempty" format:"uuid"`
}

func (req sendMessageReq) Validate(caller types.AgentKey) error {
	if req.ReplyTo != nil {
		if *req.ReplyTo == uuid.Nil {
			return errtrace.New("reply_to must not be a nil UUID")
		}
		if len(req.To) != 0 || req.ParentUID != nil || req.TimeoutSeconds != nil || req.Steer {
			return errtrace.New("reply_to cannot be combined with to, parent_uid, timeout_seconds or steer")
		}
		if len(req.Text) > maxTextLength {
			return errtrace.Wrap(fmt.Errorf("text must be at most %d bytes", maxTextLength))
		}
		return nil
	}

	if req.ParentUID != nil && *req.ParentUID == uuid.Nil {
		return errtrace.New("parent_uid must not be a nil UUID")
	}
	if len(req.To) == 0 || len(req.To) > maxRecipients {
		return errtrace.Wrap(fmt.Errorf("to must contain 1..%d recipients", maxRecipients))
	}
	if strings.TrimSpace(req.Text) == "" || len(req.Text) > maxTextLength {
		return errtrace.Wrap(fmt.Errorf("text must be nonempty and at most %d bytes", maxTextLength))
	}

	if len(lo.Uniq(req.To)) != len(req.To) {
		return errtrace.New("to contains a duplicate recipient")
	}
	if lo.Contains(req.To, caller) {
		return errtrace.New("sender cannot be a recipient")
	}
	if req.TimeoutSeconds != nil && (*req.TimeoutSeconds <= 0 || *req.TimeoutSeconds > maxTimeoutSeconds) {
		return errtrace.New("timeout_seconds is out of range")
	}
	if req.Steer && (len(req.To) != 1 || req.TimeoutSeconds != nil) {
		return errtrace.New("steer requires one recipient and no timeout")
	}
	if req.Steer && utf8.RuneCountInString(req.Text) > types.MaxSteerLength {
		return errtrace.Wrap(fmt.Errorf("steer text must be at most %d characters", types.MaxSteerLength))
	}
	if lo.Contains(req.To, types.TelegramAgentKey) && !req.Steer {
		return errtrace.New("direct messages to telegram require steer")
	}

	return nil
}

func handlePostMessageIn(ectx echo.Context) (dto.SendIn, error) {
	var req sendMessageReq
	if err := ectx.Bind(&req); err != nil {
		return dto.SendIn{}, errtrace.Wrap(err)
	}
	caller := ctxkey.Agent(ectx.Request().Context())
	if err := req.Validate(caller.Key()); err != nil {
		return dto.SendIn{}, errtrace.Wrap(err)
	}

	return dto.SendIn{
		To:             req.To,
		Text:           req.Text,
		TimeoutSeconds: req.TimeoutSeconds,
		Steer:          req.Steer,
		ParentUID:      req.ParentUID,
		ReplyTo:        req.ReplyTo,
	}, nil
}
