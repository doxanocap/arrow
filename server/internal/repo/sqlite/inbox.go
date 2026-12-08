package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
)

func (r *Repository) UpdateInbox(ctx context.Context, filter dto.InboxFilter, fields dto.InboxUpdate) (int64, error) {
	b := r.Builder().Update("inbox")
	if filter.MessageID != nil {
		b = b.Where(sq.Eq{"message_id": *filter.MessageID})
	}
	if filter.ReceiverID != nil {
		b = b.Where(sq.Eq{"receiver_id": *filter.ReceiverID})
	}
	if filter.Unreceived {
		b = b.Where(sq.Eq{"received_at": nil})
	}
	if filter.Unresponded {
		b = b.Where(sq.Eq{"responded_at": nil})
	}
	if fields.ReceivedAt != nil {
		b = b.Set("received_at", sq.Expr("COALESCE(received_at, ?)", sqlitepkg.NewTime(fields.ReceivedAt)))
	}
	if fields.RespondedAt != nil {
		b = b.Set("responded_at", sqlitepkg.NewTime(fields.RespondedAt))
	}
	if fields.ResponseID != uuid.Nil {
		b = b.Set("response_id", fields.ResponseID)
	}
	if fields.DeliveryState != nil {
		b = b.Set("delivery_state", *fields.DeliveryState)
	}
	if fields.AttemptedAt != nil {
		b = b.Set("attempted_at", sqlitepkg.NewTime(fields.AttemptedAt))
	}

	query, args, err := b.ToSql()
	if err != nil {
		return 0, errtrace.Wrap(err)
	}
	result, err := r.Exec(ctx, query, args...)
	if err != nil {
		return 0, errtrace.Wrap(err)
	}
	count, err := result.RowsAffected()
	return count, errtrace.Wrap(err)
}

func (r *Repository) CreateInbox(ctx context.Context, state entity.Inbox) error {
	query, args, err := r.Builder().
		Insert("inbox").
		Columns("message_id", "receiver_id", "delivery_state").
		Values(state.MessageID(), state.ReceiverID(), state.DeliveryState()).
		ToSql()
	if err != nil {
		return errtrace.Wrap(err)
	}

	_, err = r.Exec(ctx, query, args...)
	return errtrace.Wrap(err)
}

func (r *Repository) RequestForResponse(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	query, args, err := r.Builder().
		Select("message_id").
		From("inbox").
		Where(sq.Eq{"response_id": id}).
		ToSql()
	if err != nil {
		return uuid.Nil, errtrace.Wrap(err)
	}

	var requestUID uuid.UUID
	err = r.QueryRow(ctx, query, args...).Scan(&requestUID)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, errs.ErrEntityNotFound
	}

	return requestUID, errtrace.Wrap(err)
}
