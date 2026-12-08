package repo

import (
	"database/sql"

	"github.com/doxanocap/arrow/server/internal/repo/sqlite"
)

type Repo struct {
	sqliteRepo sqlite.Repository
}

func New(db *sql.DB) Repo {
	return Repo{sqliteRepo: sqlite.New(db)}
}

func (r *Repo) SQLite() *sqlite.Repository {
	return &r.sqliteRepo
}
