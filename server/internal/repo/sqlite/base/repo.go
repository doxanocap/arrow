package base

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"

	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
)

// Repo is the common SQL and transaction boundary embedded by Repository.
type Repo interface {
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) sqlitepkg.Row
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Builder() sq.StatementBuilderType
	Tx(ctx context.Context, fn func(ctx context.Context) error) error
}

// BaseRepo selects the connection or transaction owned by this database.
type BaseRepo struct {
	db *sql.DB
}

type transaction struct {
	owner *BaseRepo
	tx    sqlitepkg.Querier
}

func New(db *sql.DB) *BaseRepo {
	return &BaseRepo{db: db}
}

func (r *BaseRepo) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return r.conn(ctx).QueryContext(ctx, query, args...)
}

func (r *BaseRepo) QueryRow(ctx context.Context, query string, args ...any) sqlitepkg.Row {
	return r.conn(ctx).QueryRowContext(ctx, query, args...)
}

func (r *BaseRepo) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return r.conn(ctx).ExecContext(ctx, query, args...)
}

func (r *BaseRepo) Builder() sq.StatementBuilderType {
	return sq.StatementBuilder.PlaceholderFormat(sq.Question)
}

func (r *BaseRepo) conn(ctx context.Context) sqlitepkg.Querier {
	if current, ok := ctxkey.TX(ctx).(transaction); ok && current.owner == r {
		return current.tx
	}

	return r.db
}

// Tx acquires SQLite's write lock before the first read and reuses nested transactions.
func (r *BaseRepo) Tx(ctx context.Context, fn func(context.Context) error) (err error) {
	if current, ok := ctxkey.TX(ctx).(transaction); ok && current.owner == r {
		return errtrace.Wrap(fn(ctx))
	}

	conn, err := r.db.Conn(ctx)
	if err != nil {
		return errtrace.Wrap(err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return errtrace.Wrap(err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		if _, rollbackErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); rollbackErr != nil {
			err = errors.Join(err, errtrace.Wrap(rollbackErr))
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()

	txCtx := ctxkey.WithTX(ctx, transaction{owner: r, tx: conn})
	if err := fn(txCtx); err != nil {
		return errtrace.Wrap(err)
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return errtrace.Wrap(err)
	}
	committed = true

	return nil
}
