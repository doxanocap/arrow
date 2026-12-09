package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/server/internal/apps/api"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
)

// serveEngine runs the server in this process until launchd or the user stops
// it. Secrets come from config.env; the plist holds only paths. The values go
// into the environment and the server reads them with its own config loader.
func serveEngine(ctx context.Context) error {
	values, err := home.ReadConfig()
	if err != nil {
		return err
	}
	if err := checkServerConfig(values); err != nil {
		return err
	}
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return err
	}
	defaults := map[string]string{
		"ENVIRONMENT":            "prod",
		"HOST":                   home.DefaultHost,
		"TIMEOUT_CHECK_INTERVAL": "10s",
		"DEPLOY_STATE":           arrowDir,
	}
	for key, value := range defaults {
		if values[key] == "" {
			values[key] = value
		}
	}
	for key, value := range values {
		// An empty value would override the server default.
		if value == "" {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return api.Run(ctx)
}

// checkServerConfig stops the start with the key name when a value is malformed.
// An empty value keeps the server default.
func checkServerConfig(values map[string]string) error {
	var problems []error
	duration := func(key string) {
		if values[key] == "" {
			return
		}
		if d, err := time.ParseDuration(values[key]); err != nil || d <= 0 {
			problems = append(problems, fmt.Errorf("%s: give a duration such as 10s", key))
		}
	}

	if port, err := strconv.Atoi(values["PORT"]); err != nil || port < 1024 || port > 65535 {
		problems = append(problems, errors.New("PORT: a number from 1024 to 65535"))
	}
	if values["SQLITE_PATH"] == "" {
		problems = append(problems, errors.New("SQLITE_PATH is not set"))
	}
	duration("TIMEOUT_CHECK_INTERVAL")
	duration("CODEX_REQUEST_TIMEOUT")
	duration("TELEGRAM_REQUEST_TIMEOUT")
	duration("TELEGRAM_POLL_TIMEOUT")
	if values["TELEGRAM_OWNER_ID"] != "" {
		if _, err := strconv.ParseInt(values["TELEGRAM_OWNER_ID"], 10, 64); err != nil {
			problems = append(problems, errors.New("TELEGRAM_OWNER_ID: a number"))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("config.env: %w", err)
	}
	return nil
}
