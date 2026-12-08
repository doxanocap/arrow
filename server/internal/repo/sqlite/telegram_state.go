package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"

	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

func (r *Repository) TelegramOffset(ctx context.Context) (int64, error) {
	query, args, err := r.Builder().
		Select("next_offset").
		From("telegram").
		Where(sq.Eq{"id": 0}).
		ToSql()
	if err != nil {
		return 0, errtrace.Wrap(err)
	}

	row := r.QueryRow(ctx, query, args...)
	var offset int64
	if err := row.Scan(&offset); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errs.ErrEntityNotFound
		}
		return 0, errtrace.Wrap(err)
	}

	return offset, nil
}

// AdvanceTelegramOffset never moves the persisted polling position backwards.
// The caller can include it in the transaction that saves incoming messages.
func (r *Repository) AdvanceTelegramOffset(ctx context.Context, nextOffset int64) error {
	query, args, err := r.Builder().
		Update("telegram").
		Set("next_offset", sq.Expr("MAX(next_offset, ?)", nextOffset)).
		Where(sq.Eq{"id": 0}).
		ToSql()
	if err != nil {
		return errtrace.Wrap(err)
	}

	result, err := r.Exec(ctx, query, args...)
	if err != nil {
		return errtrace.Wrap(err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return errtrace.Wrap(err)
	}
	if count == 0 {
		return errs.ErrEntityNotFound
	}

	return nil
}
