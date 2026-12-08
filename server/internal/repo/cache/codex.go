package cache

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"braces.dev/errtrace"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

const (
	cacheSize       = 128
	refreshInterval = 30 * time.Minute
)

type CodexSource interface {
	ListThreads(ctx context.Context, cwd, cursor string) (dto.ThreadPage, error)
}

type AgentSource interface {
	GetAgents(ctx context.Context, filter dto.AgentFilter) ([]entity.Agent, error)
}

type catalog struct {
	pages   map[string]dto.ThreadPage
	threads []dto.Thread
	stale   bool
}

type Repository struct {
	source CodexSource
	agents AgentSource
	items  *lru.Cache[string, catalog]

	refreshMu sync.Mutex
	refreshCh chan struct{}
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func New(source CodexSource, agents AgentSource) (*Repository, error) {
	items, err := lru.New[string, catalog](cacheSize)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	return &Repository{
		source:    source,
		agents:    agents,
		items:     items,
		refreshCh: make(chan struct{}, 1),
	}, nil
}

func (r *Repository) Start(ctx context.Context) {
	ctx, r.cancel = context.WithCancel(ctx)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()

		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()

		for {
			if err := r.refreshAll(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "Codex catalog refresh failed", "error", err)
			}

			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-r.refreshCh:
			}
		}
	}()
}

func (r *Repository) Close() {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
}

// ListThreads preserves Codex cursors and refreshes a directory on demand.
func (r *Repository) ListThreads(ctx context.Context, cwd, cursor string, refresh bool) (dto.ThreadPage, error) {
	entry, ok := r.items.Get(cwd)
	if refresh || !ok {
		var err error
		entry, err = r.refreshDirectory(ctx, cwd)
		if err != nil {
			return dto.ThreadPage{}, errtrace.Wrap(err)
		}
	}
	if page, ok := entry.pages[cursor]; ok {
		return page, nil
	}

	// A cursor from an older snapshot remains a Codex cursor.
	page, err := r.source.ListThreads(ctx, cwd, cursor)
	if err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}
	return page, nil
}

// ListAgentThreads reads cached directories and schedules missing ones for refresh.
func (r *Repository) ListAgentThreads(agents []entity.Agent) ([]dto.Thread, bool) {
	directories := agentDirectories(agents)
	var (
		threads []dto.Thread
		missing bool
		stale   bool
	)
	for _, cwd := range directories {
		entry, ok := r.items.Get(cwd)
		missing = missing || !ok
		stale = stale || entry.stale
		threads = append(threads, entry.threads...)
	}
	if missing {
		select {
		case r.refreshCh <- struct{}{}:
		default:
		}
	}

	threads = lo.UniqBy(threads, func(thread dto.Thread) string {
		return thread.ID
	})
	return threads, missing || stale || len(directories) == 0
}

func (r *Repository) refreshAll(ctx context.Context) error {
	agents, err := r.agents.GetAgents(ctx, dto.AgentFilter{})
	if err != nil {
		return errtrace.Wrap(err)
	}

	directories := lo.Uniq(append(r.items.Keys(), agentDirectories(agents)...))

	var refreshErr error
	for _, cwd := range directories {
		if _, err := r.refreshDirectory(ctx, cwd); err != nil {
			refreshErr = errors.Join(refreshErr, err)
		}
	}

	return errtrace.Wrap(refreshErr)
}

func (r *Repository) refreshDirectory(ctx context.Context, cwd string) (catalog, error) {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()

	entry := catalog{pages: make(map[string]dto.ThreadPage)}
	cursor := ""
	for {
		page, err := r.source.ListThreads(ctx, cwd, cursor)
		if err != nil {
			r.markStale(cwd)
			return catalog{}, errtrace.Wrap(err)
		}
		entry.pages[cursor] = page
		entry.threads = append(entry.threads, page.Threads...)
		if page.NextCursor == nil || *page.NextCursor == "" {
			break
		}
		cursor = *page.NextCursor
		if _, exists := entry.pages[cursor]; exists {
			r.markStale(cwd)
			return catalog{}, errtrace.New("Codex catalog returned a repeated cursor")
		}
	}

	r.items.Add(cwd, entry)
	return entry, nil
}

func (r *Repository) markStale(cwd string) {
	entry, ok := r.items.Get(cwd)
	if ok {
		entry.stale = true
		r.items.Add(cwd, entry)
	}
}

func agentDirectories(agents []entity.Agent) []string {
	var directories []string
	for _, agent := range agents {
		if agent.CWD() != nil {
			directories = append(directories, agent.CWD().String())
		}
	}

	return lo.Uniq(directories)
}
