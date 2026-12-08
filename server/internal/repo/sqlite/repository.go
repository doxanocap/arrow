package sqlite

import (
	"database/sql"

	"github.com/doxanocap/arrow/server/internal/repo/sqlite/base"
)

type Repository struct {
	base.Repo
}

func New(db *sql.DB) Repository {
	return Repository{Repo: base.New(db)}
}
