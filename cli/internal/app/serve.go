package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/server/engine"
)

// serveEngine runs the server in this process until launchd or the user stops
// it. Secrets come from config.env; the plist holds only paths.
func serveEngine(ctx context.Context) error {
	values, err := readConfig()
	if err != nil {
		return err
	}
	cfg, err := engineConfig(values)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	home, err := arrowHome()
	if err != nil {
		return err
	}
	if cfg.StateDir == "" {
		cfg.StateDir = home
	}
	return engine.Serve(ctx, cfg)
}

// engineConfig maps config.env keys to the server configuration. An empty
// value keeps the server default; a malformed one stops the start with the key name.
func engineConfig(values map[string]string) (engine.Config, error) {
	var cfg engine.Config
	var problems []error
	duration := func(key string, target *time.Duration) {
		if values[key] == "" {
			return
		}
		d, err := time.ParseDuration(values[key])
		if err != nil || d <= 0 {
			problems = append(problems, fmt.Errorf("%s: give a duration such as 10s", key))
			return
		}
		*target = d
	}

	cfg.Host = values["HOST"]
	port, err := strconv.Atoi(values["PORT"])
	if err != nil || port < 1024 || port > 65535 {
		problems = append(problems, errors.New("PORT: a number from 1024 to 65535"))
	}
	cfg.Port = port
	cfg.Token = values["TOKEN"]
	cfg.SQLitePath = values["SQLITE_PATH"]
	if cfg.SQLitePath == "" {
		problems = append(problems, errors.New("SQLITE_PATH is not set"))
	}
	cfg.TemplatesPath = values["TEMPLATES_PATH"]
	cfg.CodexBinary = values["CODEX_BINARY"]
	cfg.ClaudeBinary = values["CLAUDE_BINARY"]
	cfg.ClaudeSessionsDir = values["CLAUDE_SESSIONS_DIR"]
	duration("TIMEOUT_CHECK_INTERVAL", &cfg.CheckInterval)
	duration("CODEX_REQUEST_TIMEOUT", &cfg.CodexRequestTimeout)
	cfg.TelegramHost = values["TELEGRAM_HOST"]
	cfg.TelegramToken = values["TELEGRAM_TOKEN"]
	cfg.TelegramMaster = values["TELEGRAM_MASTER"]
	duration("TELEGRAM_REQUEST_TIMEOUT", &cfg.TelegramRequestTimeout)
	duration("TELEGRAM_POLL_TIMEOUT", &cfg.TelegramPollTimeout)
	if values["TELEGRAM_OWNER_ID"] != "" {
		id, err := strconv.ParseInt(values["TELEGRAM_OWNER_ID"], 10, 64)
		if err != nil {
			problems = append(problems, errors.New("TELEGRAM_OWNER_ID: a number"))
		}
		cfg.TelegramOwnerID = id
	}
	if err := errors.Join(problems...); err != nil {
		return engine.Config{}, fmt.Errorf("config.env: %w", err)
	}
	return cfg, nil
}
