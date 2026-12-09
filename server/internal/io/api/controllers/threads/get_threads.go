package threads

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

type Service interface {
	ListCodexThreads(context.Context, string, string, bool) (dto.ThreadPage, error)
	ListClaudeThreads(ctx context.Context, cwd types.CWD, page dto.Page) (dto.ThreadPage, error)
}

type threadsRequest struct {
	CWD     string `query:"cwd"`
	Cursor  string `query:"cursor"`
	Refresh string `query:"refresh"`
}

func (req threadsRequest) Validate() error {
	if !filepath.IsAbs(req.CWD) {
		return errors.New("cwd must be absolute")
	}
	return nil
}

func handleGetThreadsIn(c echo.Context) (threadsRequest, bool, error) {
	var req threadsRequest
	if err := c.Bind(&req); err != nil {
		return threadsRequest{}, false, errtrace.Wrap(err)
	}
	if err := req.Validate(); err != nil {
		return threadsRequest{}, false, errtrace.Wrap(err)
	}

	refresh := false
	if req.Refresh != "" {
		var err error
		refresh, err = strconv.ParseBool(req.Refresh)
		if err != nil {
			return threadsRequest{}, false, errors.New("invalid refresh")
		}
	}

	req.CWD = filepath.Clean(req.CWD)
	return req, refresh, nil
}

// GetThreads godoc
//
//	@Summary	Find Codex threads by working folder
//	@Tags		codex
//	@Produce	json
//	@Param		cwd		query		string	true	"Absolute working directory (exact match)"
//	@Param		cursor	query		string	false	"Opaque next_cursor from the previous page"
//	@Param		refresh	query		boolean	false	"Reload the page from Codex"
//	@Success	200		{object}	dto.ThreadPage
//	@Failure	400,503	{object}	errs.HTTPError
//	@Router		/api/v1/providers/codex/threads [get]
func GetThreads(service Service) echo.HandlerFunc {
	return func(c echo.Context) error {
		in, refresh, err := handleGetThreadsIn(c)
		if err != nil {
			return errs.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		page, err := service.ListCodexThreads(c.Request().Context(), in.CWD, in.Cursor, refresh)
		if err != nil {
			return errs.NewHTTPError(http.StatusServiceUnavailable, "Codex catalog unavailable").WithPrivateErrs(err)
		}
		return c.JSON(http.StatusOK, page)
	}
}
