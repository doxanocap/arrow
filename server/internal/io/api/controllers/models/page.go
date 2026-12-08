package models

import (
	"fmt"
	"strconv"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

type PageRequest struct {
	After string `query:"after"`
	Limit string `query:"limit"`
}

func (r PageRequest) ToDTO() (dto.Page, error) {
	page := dto.Page{Limit: defaultPageLimit}
	if r.After != "" {
		cursor, err := dto.ParseCursor(r.After)
		if err != nil {
			return dto.Page{}, errtrace.Wrap(err)
		}
		page.After = &cursor
	}

	if r.Limit != "" {
		limit, err := strconv.Atoi(r.Limit)
		if err != nil {
			return dto.Page{}, errtrace.Wrap(err)
		}
		if limit < 1 || limit > maxPageLimit {
			return dto.Page{}, errtrace.Wrap(fmt.Errorf("limit must be between 1 and %d", maxPageLimit))
		}
		page.Limit = limit
	}

	return page, nil
}
