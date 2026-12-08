package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
)

func (r *Repository) CreateTelegramMessageLink(ctx context.Context, uid uuid.UUID, messageID int64) error {
	query, args, err := r.Builder().
		Insert("telegram").
		Columns("message_uid", "message_id").
		Values(uid, messageID).
		ToSql()
	if err != nil {
		return errtrace.Wrap(err)
	}

	_, err = r.Exec(ctx, query, args...)
	return errtrace.Wrap(err)
}

func (r *Repository) GetTelegramNote(ctx context.Context, messageID int64, receiverID types.ID) (*dto.MessageView, error) {
	query, args, err := r.selectMessage().
		Join("telegram t ON t.message_uid = m.uid").
		Where(sq.Eq{
			"t.message_id":  messageID,
			"i.receiver_id": receiverID,
			"m.type":        types.MessageSteer,
		}).
		ToSql()
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	message, err := r.scanMessage(r.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, errs.ErrEntityNotFound) {
			return nil, nil
		}
		return nil, errtrace.Wrap(err)
	}

	return &message, nil
}

func (r *Repository) TelegramReplyID(ctx context.Context, uid uuid.UUID) (int64, error) {
	query, args, err := r.Builder().
		Select("message_id").
		From("telegram").
		Where(sq.Eq{"message_uid": uid}).
		ToSql()
	if err != nil {
		return 0, errtrace.Wrap(err)
	}

	var messageID int64
	err = r.QueryRow(ctx, query, args...).Scan(&messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return messageID, errtrace.Wrap(err)
}
