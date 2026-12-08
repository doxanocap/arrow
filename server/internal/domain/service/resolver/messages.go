package resolver

import (
	"context"
	"errors"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

// GetMessage resolves a recipient's message and maps missing records to not found.
func (s *Service) GetMessage(ctx context.Context, filter dto.GetMessageFilter) (dto.MessageView, error) {
	message, err := s.repo.GetMessage(ctx, filter)
	if err != nil {
		if errors.Is(err, errs.ErrEntityNotFound) {
			return dto.MessageView{}, errs.ErrNotFound().WithPrivateErrs(err)
		}
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	return message, nil
}
