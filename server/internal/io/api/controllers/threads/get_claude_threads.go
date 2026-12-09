package threads

import (
	"net/http"

	"braces.dev/errtrace"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
)

// GetClaudeThreads godoc
//
//	@Summary		Find Claude Code sessions by working folder
//	@Description	The server reads Claude Code session files. The response holds id, title and modification time, without conversation text.
//	@Tags			claude
//	@Produce		json
//	@Param			cwd		query		string	true	"Absolute path of the working folder (exact match)"
//	@Param			after	query		string	false	"Cursor of the previous page"
//	@Param			limit	query		int		false	"Page size"	default(100)	minimum(1)	maximum(200)
//	@Success		200		{object}	dto.ThreadPage
//	@Failure		400,500	{object}	errs.HTTPError
//	@Router			/api/v1/providers/claude/threads [get]
func (c *Controller) GetClaudeThreads() echo.HandlerFunc {
	return func(ectx echo.Context) error {
		cwd, page, err := handleGetClaudeThreadsIn(ectx)
		if err != nil {
			return errs.ErrBadRequest().WithPrivateErrs(err)
		}

		out, err := c.service.ListClaudeThreads(ectx.Request().Context(), cwd, page)
		if err != nil {
			return errtrace.Wrap(err)
		}

		return ectx.JSON(http.StatusOK, out)
	}
}

func handleGetClaudeThreadsIn(ectx echo.Context) (types.CWD, dto.Page, error) {
	var req models.PageRequest
	if err := ectx.Bind(&req); err != nil {
		return types.CWD{}, dto.Page{}, errtrace.Wrap(err)
	}

	page, err := req.ToDTO()
	if err != nil {
		return types.CWD{}, dto.Page{}, errtrace.Wrap(err)
	}

	cwd, err := types.ParseCWD(ectx.QueryParam("cwd"))
	if err != nil {
		return types.CWD{}, dto.Page{}, errtrace.Wrap(err)
	}

	return cwd, page, nil
}
