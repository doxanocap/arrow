package providers

import (
	"context"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

// ListCodexThreads lists one cached page of Codex conversations for a directory.
func (s *Service) ListCodexThreads(ctx context.Context, cwd, cursor string, refresh bool) (dto.ThreadPage, error) {
	page, err := s.codexCache.ListThreads(ctx, cwd, cursor, refresh)
	if err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}

	return page, nil
}
