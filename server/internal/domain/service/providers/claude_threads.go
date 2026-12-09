package providers

import (
	"context"
	"errors"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// ListClaudeThreads lists one page of Claude Code sessions started in cwd.
func (s *Service) ListClaudeThreads(ctx context.Context, cwd types.CWD, page dto.Page) (dto.ThreadPage, error) {
	if s.claude == nil {
		return dto.ThreadPage{}, errors.New("claude catalog is not configured")
	}

	out, err := s.claude.ListThreads(ctx, cwd, page)
	if err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}

	return out, nil
}
