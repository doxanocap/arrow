package sqlite

import (
	"context"
	"database/sql"
)

// Row is shared by sql.Row and sql.Rows when restoring a stored entity.
type Row interface {
	Scan(dest ...any) error
}

// Querier is implemented by both the database connection and its transaction.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}
