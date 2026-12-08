package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"

	"braces.dev/errtrace"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	migrations "github.com/doxanocap/arrow/server/migrations/sqlite"
)

// Open owns one connection and applies embedded migrations.
func Open(ctx context.Context, path string) (_ *sql.DB, err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	if err := file.Close(); err != nil {
		return nil, errtrace.Wrap(err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()

	if _, err = db.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
		return nil, errtrace.Wrap(err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations.Files)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	if _, err = provider.Up(ctx); err != nil {
		return nil, errtrace.Wrap(err)
	}

	return db, nil
}
