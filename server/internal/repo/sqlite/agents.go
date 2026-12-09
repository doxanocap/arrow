package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"braces.dev/errtrace"
	sq "github.com/Masterminds/squirrel"
	sqlitedriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
)

const agentsTable = "agents"

// CreateAgent stores a new agent. An existing key or session is a conflict.
func (r *Repository) CreateAgent(ctx context.Context, agent entity.Agent) (entity.Agent, error) {
	query, args, err := sq.Insert(agentsTable).
		Columns("name", "role", "description", "harness", "session_id", "cwd").
		Values(agent.Key(), agent.Role(), agent.Description(), agent.Harness(), agent.Session(), agent.CWD()).
		Suffix("RETURNING id, name, role, description, harness, session_id, cwd").
		ToSql()
	if err != nil {
		return entity.Agent{}, errtrace.Wrap(err)
	}

	out, err := r.scanAgent(r.QueryRow(ctx, query, args...))
	return out, agentConflict(err)
}

// agentConflict maps unique violations on agents to domain conflicts.
func agentConflict(err error) error {
	var sqliteErr *sqlitedriver.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return errtrace.Wrap(err)
	}
	switch {
	case strings.Contains(sqliteErr.Error(), "agents.name"):
		return errs.ErrAgentKeyConflict
	case strings.Contains(sqliteErr.Error(), "agents.session_id"):
		return errs.ErrAgentSessionConflict
	}
	return errtrace.Wrap(err)
}

func (r *Repository) GetAgent(ctx context.Context, filter dto.AgentFilter) (entity.Agent, error) {
	query, args, err := r.selectAgent().Where(agentConditions(filter)).Limit(1).ToSql()
	if err != nil {
		return entity.Agent{}, errtrace.Wrap(err)
	}

	row := r.QueryRow(ctx, query, args...)
	return r.scanAgent(row)
}

func (r *Repository) GetAgentsByKeys(ctx context.Context, keys []types.AgentKey) (map[types.AgentKey]entity.Agent, error) {
	agents := make(map[types.AgentKey]entity.Agent, len(keys))
	if len(keys) == 0 {
		return agents, nil
	}

	items, err := r.GetAgents(ctx, dto.AgentFilter{Keys: keys})
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	for _, agent := range items {
		agents[agent.Key()] = agent
	}
	return agents, nil
}

func (r *Repository) GetAgents(ctx context.Context, filter dto.AgentFilter) ([]entity.Agent, error) {
	query, args, err := r.selectAgent().
		Where(agentConditions(filter)).
		OrderBy("a.name").
		ToSql()
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	rows, err := r.Query(ctx, query, args...)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	defer rows.Close()

	agents := []entity.Agent{}
	for rows.Next() {
		agent, err := r.scanAgent(rows)
		if err != nil {
			return nil, errtrace.Wrap(err)
		}

		agents = append(agents, agent)
	}

	return agents, errtrace.Wrap(rows.Err())
}

func agentConditions(filter dto.AgentFilter) sq.And {
	conditions := sq.And{}
	if filter.ID != nil {
		conditions = append(conditions, sq.Eq{"id": *filter.ID})
	}
	if filter.Key != nil {
		conditions = append(conditions, sq.Eq{"name": *filter.Key})
	}
	if filter.Keys != nil {
		conditions = append(conditions, sq.Eq{"name": filter.Keys})
	}
	if filter.Harness != nil {
		conditions = append(conditions, sq.Eq{"harness": *filter.Harness})
	}
	if filter.Session != nil {
		conditions = append(conditions, sq.Eq{"session_id": *filter.Session})
	}
	return conditions
}

func (r *Repository) selectAgent() sq.SelectBuilder {
	return r.Builder().
		Select(
			"a.id",
			"a.name",
			"a.role",
			"a.description",
			"a.harness",
			"a.session_id",
			"a.cwd",
		).
		From(agentsTable + " a")
}

func (r *Repository) scanAgent(row sqlitepkg.Row) (entity.Agent, error) {
	var (
		id                         types.ID
		key                        types.AgentKey
		role                       string
		description                string
		harness                    types.Harness
		session                    *string
		cwd                        *types.CWD
	)

	err := row.Scan(
		&id,
		&key,
		&role,
		&description,
		&harness,
		&session,
		&cwd,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Agent{}, errs.ErrEntityNotFound
		}

		return entity.Agent{}, errtrace.Wrap(err)
	}
	if !id.IsValid() {
		return entity.Agent{}, errtrace.New("stored agent key must be positive")
	}
	return entity.ScanAgent(
		id, key,
		role, description, harness, session, cwd,
	)
}

func (r *Repository) UpdateAgent(ctx context.Context, filter dto.AgentFilter, fields dto.AgentUpdate) (int64, error) {
	b := r.Builder().Update(agentsTable).Where(agentConditions(filter))
	if fields.Key != nil {
		b = b.Set("name", *fields.Key)
	}
	if fields.Role != nil {
		b = b.Set("role", *fields.Role)
	}
	if fields.Description != nil {
		b = b.Set("description", *fields.Description)
	}
	if fields.Harness != nil {
		b = b.Set("harness", *fields.Harness)
	}
	if fields.Session != nil {
		b = b.Set("session_id", *fields.Session)
	}
	if fields.CWD != nil {
		b = b.Set("cwd", *fields.CWD)
	}

	query, args, err := b.ToSql()
	if err != nil {
		return 0, errtrace.Wrap(err)
	}
	result, err := r.Exec(ctx, query, args...)
	if err != nil {
		return 0, agentConflict(err)
	}
	count, err := result.RowsAffected()
	return count, errtrace.Wrap(err)
}
