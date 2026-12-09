package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"braces.dev/errtrace"
	"golang.org/x/sync/errgroup"

	"github.com/doxanocap/arrow/server/internal/app/worker"
	"github.com/doxanocap/arrow/server/internal/clients/claude"
	"github.com/doxanocap/arrow/server/internal/clients/codex"
	telegramclient "github.com/doxanocap/arrow/server/internal/clients/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/service/agents"
	agentcontracts "github.com/doxanocap/arrow/server/internal/domain/service/agents/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/messages"
	"github.com/doxanocap/arrow/server/internal/domain/service/providers"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
	"github.com/doxanocap/arrow/server/internal/domain/service/status"
	httpapi "github.com/doxanocap/arrow/server/internal/io/api"
	agentcontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/agents"
	messagecontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/messages"
	statuscontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/status"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
	"github.com/doxanocap/arrow/server/internal/pkg/logger"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
	"github.com/doxanocap/arrow/server/internal/pkg/versions"
	"github.com/doxanocap/arrow/server/internal/repo"
	"github.com/doxanocap/arrow/server/internal/repo/cache"
)

type App struct {
	cfg      config.Config
	template templates.Template
	pool     *sql.DB
	storage  repo.Repo
}

func newApp(ctx context.Context, cfg config.Config, template templates.Template) (*App, error) {
	pool, err := sqlitepkg.Open(ctx, cfg.SQLite.Path)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	return &App{
		cfg:      cfg,
		template: template,
		pool:     pool,
		storage:  repo.New(pool),
	}, nil
}

func Run(ctx context.Context) error {
	cfg, err := config.InitConfig()
	if err != nil {
		return errtrace.Wrap(err)
	}
	if err := logger.SetupLogger(cfg.App.LogFile); err != nil {
		return errtrace.Wrap(err)
	}

	slog.InfoContext(ctx, "Arrow starting",
		"version", versions.Version,
		"commit", versions.Commit,
		"build_time", versions.Date,
	)

	return RunConfig(ctx, *cfg)
}

// RunConfig starts the server from a ready configuration and stops with ctx.
func RunConfig(ctx context.Context, cfg config.Config) error {
	template, err := templates.Load(cfg.App.TemplatesPath)
	if err != nil {
		return errtrace.Wrap(err)
	}
	app, err := newApp(ctx, cfg, template)
	if err != nil {
		return errtrace.Wrap(err)
	}
	defer app.pool.Close()

	return app.Serve(ctx)
}

func (a *App) Serve(ctx context.Context) error {
	cfg := a.cfg
	lifecycleCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Missing Codex, Claude or Telegram leaves the engine running: messages
	// for an unavailable recipient stay pending, and /status shows the reason.
	codexClient, err := codex.New(lifecycleCtx, cfg.Codex, a.template)
	if err != nil {
		slog.WarnContext(ctx, "Codex is unavailable", "error", err)
	}
	claudeClient, err := claude.New(cfg.Claude, a.template)
	if err != nil {
		return errtrace.Wrap(err)
	}

	agentService := agents.NewService(a.storage.SQLite(), map[types.Harness]agentcontracts.SessionClient{
		types.HarnessCodex:  codexClient,
		types.HarnessClaude: claudeClient,
	}).WithStateDir(cfg.App.StateDir)

	tgClient, err := telegramclient.New(cfg.Telegram)
	if err != nil && cfg.Telegram.Enabled() {
		slog.WarnContext(ctx, "Telegram is unavailable", "error", err)
	}

	messageResolver := resolver.NewService(
		a.storage.SQLite(),
		codexClient,
		tgClient,
		cfg.Telegram,
		a.template,
		claudeClient,
	)

	codexCache, err := cache.New(codexClient, a.storage.SQLite())
	if err != nil {
		return errtrace.Wrap(err)
	}
	codexCache.Start(lifecycleCtx)
	defer codexCache.Close()

	providerService := providers.NewService(
		a.storage.SQLite(),
		tgClient,
		messageResolver,
		codexCache,
		agentService,
		cfg.Telegram,
	).WithClaudeCatalog(claudeClient)

	messageService := messages.NewService(a.storage.SQLite(), messageResolver)
	jobs := []worker.Job{
		worker.NewMessageTimeoutJob(messageService),
		worker.NewMessageDispatchJob(messageResolver),
	}
	if cfg.Telegram.Enabled() {
		jobs = append(jobs, worker.NewTelegramPollJob(providerService))
	}
	messageWorker := worker.NewWorker(cfg.TimeoutChecker.Interval, jobs...)

	server := httpapi.NewServer(cfg.App.Host, cfg.App.Port).SetupRoutes(
		agentcontroller.New(agentService).WithMasterPrompt(a.template.Master.InstructionPrompt),
		messagecontroller.New(messageService),
		statuscontroller.New(status.NewService(agentService, messageWorker, cfg.Telegram)),
		providerService,
		agentService,
		cfg.App.Token,
	)

	group, groupCtx := errgroup.WithContext(lifecycleCtx)
	// Built-in sessions are prepared after the API is up: a slow first turn
	// must not delay readiness. Their state is visible in /status meanwhile.
	group.Go(func() error {
		agentService.PrepareBuiltins(groupCtx)
		return nil
	})
	group.Go(func() error {
		messageWorker.Serve(groupCtx)
		messageWorker.WaitShutdown()
		return nil
	})
	group.Go(func() error {
		err := server.Serve(groupCtx)
		if errors.Is(err, http.ErrServerClosed) && groupCtx.Err() != nil {
			return nil
		}
		if err == nil {
			return errtrace.New("http server stopped unexpectedly")
		}
		return errtrace.Wrap(err)
	})
	group.Go(func() error {
		<-groupCtx.Done()
		shutdownCtx, stop := context.WithTimeout(ctxkey.Detach(ctx), 10*time.Second)
		defer stop()

		err := server.Shutdown(shutdownCtx)
		if err != nil {
			err = errors.Join(err, server.Close())
		}
		server.Wait()
		return errtrace.Wrap(err)
	})

	return errtrace.Wrap(group.Wait())
}
