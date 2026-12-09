// Package engine runs the Arrow server inside another binary. Internal
// packages stay closed: the caller passes plain values and a context.
package engine

import (
	"context"
	"log/slog"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/app/api"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/logger"
	"github.com/doxanocap/arrow/server/internal/pkg/versions"
)

// Config holds every value the server needs. Zero values take the defaults
// noted on each field; Port and SQLitePath are required.
type Config struct {
	// Host is the listen address. Default 127.0.0.1.
	Host string
	Port int
	// Token authorizes the owner's window as the user agent; empty disables it.
	Token string
	// SQLitePath is the database file.
	SQLitePath string
	// LogFile mirrors the log to a file; empty logs to stderr only.
	LogFile string
	// StateDir is the folder in which the built-in agents run. Default: the working directory.
	StateDir string
	// TemplatesPath overrides the embedded templates.yaml.
	TemplatesPath string
	// CheckInterval is the period of the timeout and delivery tick. Default 10s.
	CheckInterval time.Duration

	// CodexBinary defaults to "codex", ClaudeBinary to "claude".
	CodexBinary         string
	CodexRequestTimeout time.Duration // Default 10s.
	ClaudeBinary        string
	// ClaudeSessionsDir is Claude Code's registry of running sessions. Default ~/.claude/sessions.
	ClaudeSessionsDir string

	// Telegram is on when TelegramToken and TelegramOwnerID are set.
	TelegramToken          string
	TelegramOwnerID        int64
	TelegramMaster         string // arrow-codex or arrow-claude. Default arrow-claude.
	TelegramHost           string // Default https://api.telegram.org.
	TelegramRequestTimeout time.Duration
	TelegramPollTimeout    time.Duration
}

// Serve runs the server until ctx is cancelled, then shuts it down.
// It returns nil after a requested stop.
func Serve(ctx context.Context, cfg Config) error {
	internal, err := cfg.toInternal()
	if err != nil {
		return errtrace.Wrap(err)
	}
	if err := logger.SetupLogger(internal.App.LogFile); err != nil {
		return errtrace.Wrap(err)
	}

	slog.InfoContext(ctx, "Arrow starting",
		"version", versions.Version,
		"commit", versions.Commit,
		"build_time", versions.Date,
	)
	return errtrace.Wrap(api.RunConfig(ctx, internal))
}

func (c Config) toInternal() (config.Config, error) {
	if c.Port <= 0 {
		return config.Config{}, errtrace.New("port is required")
	}
	if c.SQLitePath == "" {
		return config.Config{}, errtrace.New("sqlite path is required")
	}

	cfg := config.Config{
		App: config.App{
			Environment:   types.EnvProd,
			Host:          orDefault(c.Host, "127.0.0.1"),
			Port:          c.Port,
			LogFile:       c.LogFile,
			Token:         c.Token,
			TemplatesPath: c.TemplatesPath,
			StateDir:      c.StateDir,
		},
		SQLite: config.SQLite{Path: c.SQLitePath},
		Codex: config.Codex{
			Binary:         orDefault(c.CodexBinary, "codex"),
			RequestTimeout: orDefault(c.CodexRequestTimeout, 10*time.Second),
		},
		Claude: config.Claude{
			Binary:      orDefault(c.ClaudeBinary, "claude"),
			SessionsDir: c.ClaudeSessionsDir,
		},
		Telegram: config.Telegram{
			Host:           orDefault(c.TelegramHost, "https://api.telegram.org"),
			Token:          c.TelegramToken,
			OwnerID:        c.TelegramOwnerID,
			Master:         types.AgentKey(orDefault(c.TelegramMaster, string(types.ClaudeAgentKey))),
			RequestTimeout: orDefault(c.TelegramRequestTimeout, 35*time.Second),
			PollTimeout:    orDefault(c.TelegramPollTimeout, 25*time.Second),
		},
		TimeoutChecker: config.TimeoutChecker{Interval: orDefault(c.CheckInterval, 10*time.Second)},
	}
	if err := cfg.Telegram.Validate(); err != nil {
		return config.Config{}, errtrace.Wrap(err)
	}
	return cfg, nil
}

func orDefault[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}
