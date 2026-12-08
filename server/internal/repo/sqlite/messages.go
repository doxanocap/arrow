package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
)

// CreateMessage persists one immutable piece of content.
func (r *Repository) CreateMessage(ctx context.Context, message entity.Message) (entity.Message, error) {
	var (
		sender *types.ID
		source *string
	)
	if message.SenderID().IsValid() {
		sender = new(message.SenderID())
	}
	if message.Source() != "" {
		source = new(message.Source())
	}

	uid, err := uuid.NewV7()
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}
	query, args, err := r.Builder().
		Insert("messages").
		Columns(
			"uid",
			"sender_id",
			"source",
			"type",
			"text",
			"sent_at",
			"timeout_at",
			"parent_uid",
			"request_id",
		).
		Values(
			uid,
			sender,
			source,
			message.Type(),
			message.Text(),
			sqlitepkg.NewTime(new(message.CreatedAt())),
			sqlitepkg.NewTime(message.Deadline()),
			message.ParentUID(),
			message.RequestID(),
		).
		ToSql()
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}

	_, err = r.Exec(ctx, query, args...)
	if err != nil {
		return entity.Message{}, errtrace.Wrap(err)
	}

	return entity.ScanMessage(
		uid, message.SenderID(), message.Source(), message.Text(),
		message.Type(), message.CreatedAt(), message.Deadline(), nil,
		message.ParentUID(), message.RequestID(),
	)
}

// GetMessageForDelivery returns the waiting row whose turn came: never tried
// rows by sent time, tried ones by their last attempt, so a failed row moves
// to the back of the queue. Within the same millisecond untried rows go first. A request waits while its recipient has an active
// one; the owner's Telegram requests do not wait, they only go to the master.
// An active request is delivered, unanswered and not past its timeout.
func (r *Repository) GetMessageForDelivery(ctx context.Context, now time.Time) (dto.MessageView, error) {
	query, args, err := r.selectMessage().
		Where(sq.Eq{
			"i.received_at":    nil,
			"i.responded_at":   nil,
			"i.delivery_state": []string{"pending", "rejected"},
		}).
		Where(sq.Or{
			sq.Eq{"a.harness": []types.Harness{types.HarnessCodex, types.HarnessClaude}},
			sq.Eq{"a.name": types.TelegramAgentKey},
		}).
		Where(`NOT (m.type = 'request' AND s.name != ? AND EXISTS (
			SELECT 1 FROM inbox ai JOIN messages am ON am.uid = ai.message_id
			WHERE ai.receiver_id = i.receiver_id AND am.type = 'request' AND ai.responded_at IS NULL
			AND (ai.received_at IS NOT NULL OR ai.delivery_state IN ('queued', 'unknown'))
			AND (am.timeout_at IS NULL OR am.timeout_at > ?)
		))`, types.TelegramAgentKey, sqlitepkg.NewTime(&now)).
		OrderBy("COALESCE(i.attempted_at, m.sent_at)", "i.attempted_at IS NOT NULL", "m.uid").
		Limit(1).
		ToSql()
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	rows, err := r.Query(ctx, query, args...)
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	page, err := r.scanMessagePage(rows, nil)
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}
	if len(page.Messages) == 0 {
		return dto.MessageView{}, errs.ErrEntityNotFound
	}

	return page.Messages[0], nil
}

func (r *Repository) selectMessage() sq.SelectBuilder {
	return r.Builder().
		Select(
			"m.uid",
			"m.text",
			"m.source",
			"m.sent_at",
			"m.timeout_at",
			"m.type",
			"m.ack_at",
			"m.parent_uid",
			"m.request_id",

			"i.receiver_id",
			"i.delivery_state",
			"i.received_at",
			"i.responded_at",
			"i.response_id",

			"s.id",
			"s.name",
			"s.role",
			"s.description",
			"s.harness",
			"s.session_id",
			"s.cwd",

			"a.name",
			"a.role",
			"a.description",
			"a.harness",
			"a.session_id",
			"a.cwd",
		).
		From("messages m").
		LeftJoin("inbox i ON i.message_id = m.uid").
		LeftJoin("agents s ON s.id = m.sender_id").
		LeftJoin("agents a ON a.id = i.receiver_id")
}

func (r *Repository) scanMessage(row sqlitepkg.Row) (dto.MessageView, error) {
	var raw struct {
		uid       uuid.UUID
		text      string
		source    *string
		sent      sqlitepkg.Time
		deadline  sqlitepkg.Time
		kind      string
		ack       sqlitepkg.Time
		parentUID *uuid.UUID
		requestID *string

		receiverID    *types.ID
		deliveryState *string
		received      sqlitepkg.Time
		responded     sqlitepkg.Time
		responseID    *uuid.UUID

		senderID          *types.ID
		senderName        *types.AgentKey
		senderRole        *string
		senderDescription *string
		senderHarness     *types.Harness
		senderSession     *string
		senderCWD         *types.CWD

		receiverName        *types.AgentKey
		receiverRole        *string
		receiverDescription *string
		receiverHarness     *types.Harness
		receiverSession     *string
		receiverCWD         *types.CWD
	}

	err := row.Scan(
		&raw.uid,
		&raw.text,
		&raw.source,
		&raw.sent,
		&raw.deadline,
		&raw.kind,
		&raw.ack,
		&raw.parentUID,
		&raw.requestID,

		&raw.receiverID,
		&raw.deliveryState,
		&raw.received,
		&raw.responded,
		&raw.responseID,

		&raw.senderID,
		&raw.senderName,
		&raw.senderRole,
		&raw.senderDescription,
		&raw.senderHarness,
		&raw.senderSession,
		&raw.senderCWD,

		&raw.receiverName,
		&raw.receiverRole,
		&raw.receiverDescription,
		&raw.receiverHarness,
		&raw.receiverSession,
		&raw.receiverCWD,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return dto.MessageView{}, errs.ErrEntityNotFound
		}
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	if !raw.sent.Valid {
		return dto.MessageView{}, errtrace.New("message sent_at is NULL")
	}
	if raw.uid == uuid.Nil || (raw.responseID != nil && *raw.responseID == uuid.Nil) {
		return dto.MessageView{}, errtrace.New("message ID is nil")
	}
	kind, err := types.ParseMessageType(raw.kind)
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}
	message, err := entity.ScanMessage(
		raw.uid, lo.FromPtr(raw.senderID), lo.FromPtr(raw.source), raw.text, kind,
		raw.sent.Time, raw.deadline.Pointer(), raw.ack.Pointer(),
		raw.parentUID, raw.requestID,
	)
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	var (
		state     entity.Inbox
		sender    entity.Agent
		recipient entity.Agent
	)
	if raw.senderID != nil {
		sender, err = entity.ScanAgent(*raw.senderID, lo.FromPtr(raw.senderName), lo.FromPtr(raw.senderRole),
			lo.FromPtr(raw.senderDescription), lo.FromPtr(raw.senderHarness), raw.senderSession, raw.senderCWD)
		if err != nil {
			return dto.MessageView{}, errtrace.Wrap(err)
		}
	}
	if raw.receiverID != nil {
		state, err = entity.ScanInbox(
			raw.uid, *raw.receiverID, lo.FromPtr(raw.deliveryState),
			raw.received.Pointer(), raw.responded.Pointer(), raw.responseID,
		)
		if err != nil {
			return dto.MessageView{}, errtrace.Wrap(err)
		}
		recipient, err = entity.ScanAgent(*raw.receiverID, lo.FromPtr(raw.receiverName), lo.FromPtr(raw.receiverRole),
			lo.FromPtr(raw.receiverDescription), lo.FromPtr(raw.receiverHarness), raw.receiverSession, raw.receiverCWD)
		if err != nil {
			return dto.MessageView{}, errtrace.Wrap(err)
		}
	}

	return dto.MessageView{
		Message:   message,
		Sender:    sender,
		Recipient: recipient,
		State:     state,
	}, nil
}

// GetMessageForRecipient binds an action to its recipient and hides undelivered requests.
func (r *Repository) GetMessageForRecipient(ctx context.Context, id uuid.UUID, receiver types.ID) (dto.MessageView, error) {
	return r.GetMessage(ctx, dto.GetMessageFilter{
		UID:                     id,
		ReceiverID:              receiver,
		HideUndeliveredRequests: true,
	})
}

func (r *Repository) GetMessage(ctx context.Context, filter dto.GetMessageFilter) (dto.MessageView, error) {
	b := r.selectMessage().Where(sq.Eq{
		"m.uid":         filter.UID,
		"i.receiver_id": filter.ReceiverID,
	})
	if filter.HideUndeliveredRequests {
		b = b.Where("(m.type != 'request' OR i.delivery_state IN ('queued', 'unknown'))")
	}

	query, args, err := b.ToSql()
	if err != nil {
		return dto.MessageView{}, errtrace.Wrap(err)
	}

	row := r.QueryRow(ctx, query, args...)
	return r.scanMessage(row)
}

func (r *Repository) ListMessages(
	ctx context.Context,
	filter dto.ListMessagesIn,
	page dto.Page,
) (dto.MessagePage, error) {
	// Filtered lists read a chain forward; the feed reads back from the newest.
	b, cursor, order := r.selectMessage(), ">", []string{"m.sent_at", "m.uid"}
	if filter.Feed() {
		cursor, order = "<", []string{"m.sent_at DESC", "m.uid DESC"}
	}
	if page.After != nil {
		b = b.Where("(m.sent_at, m.uid) "+cursor+" (?, ?)", sqlitepkg.NewTime(&page.After.SentAt), page.After.ID)
	}
	if !filter.Peer.IsZero() {
		b = b.Where(sq.Or{
			sq.Eq{"s.name": filter.AgentKey, "a.name": filter.Peer},
			sq.Eq{"s.name": filter.Peer, "a.name": filter.AgentKey},
		})
	} else if !filter.AgentKey.IsZero() {
		b = b.Where(sq.Or{sq.Eq{"s.name": filter.AgentKey}, sq.Eq{"a.name": filter.AgentKey}})
	}
	if !filter.From.IsZero() {
		b = b.Where(sq.Eq{"s.name": filter.From})
	}
	if !filter.To.IsZero() {
		b = b.Where(sq.Eq{"a.name": filter.To})
	}
	if filter.RequestID != nil {
		b = b.Where(sq.Eq{"m.request_id": filter.RequestID.String()})
	}

	query, args, err := b.OrderBy(order...).Suffix("LIMIT ?", page.Limit).ToSql()
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	rows, err := r.Query(ctx, query, args...)
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	out, err := r.scanMessagePage(rows, page.After)
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}
	if len(out.Messages) < page.Limit {
		out.Next = nil
	}

	return out, nil
}

// GetMessages lists messages visible to the viewer and matching the explicit filters.
func (r *Repository) GetMessages(
	ctx context.Context,
	viewerID types.ID,
	filter dto.GetMessagesFilter,
	page dto.Page,
) (dto.MessagePage, error) {
	b := r.selectMessage().
		Where(sq.Or{
			sq.Eq{"m.sender_id": viewerID},
			sq.Eq{"i.receiver_id": viewerID},
		}).
		Where("NOT (m.type = 'request' AND COALESCE(i.receiver_id = ? AND i.delivery_state IN ('pending', 'rejected'), 0))", viewerID)
	if page.After != nil {
		b = b.Where("(m.sent_at, m.uid) > (?, ?)", sqlitepkg.NewTime(&page.After.SentAt), page.After.ID)
	}
	if filter.ReceiverID != nil {
		b = b.Where(sq.Eq{"i.receiver_id": *filter.ReceiverID})
	}
	if filter.PeerID != nil {
		b = b.Where(sq.Or{
			sq.Eq{"m.sender_id": viewerID, "i.receiver_id": *filter.PeerID},
			sq.Eq{"m.sender_id": *filter.PeerID, "i.receiver_id": viewerID},
		})
	}

	query, args, err := b.OrderBy("m.sent_at", "m.uid").Suffix("LIMIT ?", page.Limit).ToSql()
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	rows, err := r.Query(ctx, query, args...)
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	return r.scanMessagePage(rows, page.After)
}

func (r *Repository) CountTimeouts(ctx context.Context, now time.Time) (int64, error) {
	query, args, err := r.Builder().
		Select("count(*)").
		From("inbox i").
		Join("messages m ON m.uid = i.message_id").
		Where(sq.LtOrEq{"m.timeout_at": sqlitepkg.NewTime(&now)}).
		Where(sq.Eq{"i.responded_at": nil}).
		ToSql()
	if err != nil {
		return 0, errtrace.Wrap(err)
	}

	var count int64
	err = r.QueryRow(ctx, query, args...).Scan(&count)
	return count, errtrace.Wrap(err)
}

func (r *Repository) GetTimeoutMessages(ctx context.Context, page dto.Page, now time.Time) (dto.MessagePage, error) {
	ids := r.Builder().
		Select("m.uid").
		From("messages m").
		Where(sq.LtOrEq{"m.timeout_at": sqlitepkg.NewTime(&now)}).
		Where("EXISTS (SELECT 1 FROM inbox i WHERE i.message_id = m.uid AND i.responded_at IS NULL)")
	if page.After != nil {
		ids = ids.Where("(m.sent_at, m.uid) > (?, ?)", sqlitepkg.NewTime(&page.After.SentAt), page.After.ID)
	}
	ids = ids.OrderBy("m.sent_at", "m.uid").Suffix("LIMIT ?", page.Limit)

	query, args, err := r.selectMessage().
		Where(sq.Expr("m.uid IN (?)", ids)).
		Where(sq.Eq{"i.responded_at": nil}).
		OrderBy("m.sent_at", "m.uid", "i.receiver_id").
		ToSql()
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	rows, err := r.Query(ctx, query, args...)
	if err != nil {
		return dto.MessagePage{}, errtrace.Wrap(err)
	}

	return r.scanMessagePage(rows, page.After)
}

func (r *Repository) scanMessagePage(rows *sql.Rows, after *dto.Cursor) (dto.MessagePage, error) {
	defer rows.Close()

	out := dto.MessagePage{Messages: []dto.MessageView{}, Next: after}
	for rows.Next() {
		message, err := r.scanMessage(rows)
		if err != nil {
			return dto.MessagePage{}, errtrace.Wrap(err)
		}

		out.Messages = append(out.Messages, message)
		out.Next = &dto.Cursor{SentAt: message.Message.CreatedAt(), ID: message.Message.UID()}
	}
	return out, errtrace.Wrap(rows.Err())
}

func (r *Repository) CompleteRequest(ctx context.Context, id uuid.UUID) error {
	query, args, err := r.Builder().
		Update("messages").
		Set("ack_at", sq.Expr(`COALESCE(ack_at, (SELECT MAX(response.ack_at)
			FROM inbox ri JOIN messages response ON response.uid = ri.response_id
			WHERE ri.message_id = messages.uid))`)).
		Where(sq.Eq{"uid": id, "type": types.MessageRequest}).
		Where(`NOT EXISTS (SELECT 1 FROM inbox i LEFT JOIN messages response ON response.uid = i.response_id
			WHERE i.message_id = messages.uid AND (i.responded_at IS NULL OR (i.response_id IS NOT NULL AND response.ack_at IS NULL)))`).
		Suffix("RETURNING uid, sender_id, source, text, type, sent_at, timeout_at, ack_at, parent_uid, request_id").
		ToSql()
	if err != nil {
		return errtrace.Wrap(err)
	}

	var (
		messageID uuid.UUID
		senderID  *types.ID
		source    *string
		text      string
		kind      string
		sent      sqlitepkg.Time
		deadline  sqlitepkg.Time
		ack       sqlitepkg.Time
		parentUID *uuid.UUID
		requestID *string
	)
	err = r.QueryRow(ctx, query, args...).Scan(
		&messageID, &senderID, &source, &text, &kind,
		&sent, &deadline, &ack, &parentUID, &requestID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return errtrace.Wrap(err)
	}
	if !sent.Valid || messageID == uuid.Nil {
		return errtrace.New("invalid stored message")
	}
	messageType, err := types.ParseMessageType(kind)
	if err != nil {
		return errtrace.Wrap(err)
	}
	_, err = entity.ScanMessage(
		messageID, lo.FromPtr(senderID), lo.FromPtr(source), text, messageType,
		sent.Time, deadline.Pointer(), ack.Pointer(), parentUID, requestID,
	)
	return errtrace.Wrap(err)
}

func (r *Repository) UpdateMessage(ctx context.Context, filter dto.MessageFilter, fields dto.MessageUpdate) (int64, error) {
	b := r.Builder().Update("messages").Where(sq.Eq{"uid": filter.UID})
	if filter.Type != nil {
		b = b.Where(sq.Eq{"type": *filter.Type})
	}
	if fields.AckAt != nil {
		b = b.Set("ack_at", sq.Expr("COALESCE(ack_at, ?)", sqlitepkg.NewTime(fields.AckAt)))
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
