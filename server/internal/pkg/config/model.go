package config

import (
	"fmt"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

type Config struct {
	App            App
	SQLite         SQLite
	Codex          Codex
	Claude         Claude
	Telegram       Telegram
	TimeoutChecker TimeoutChecker
}

type App struct {
	Environment types.Env `envconfig:"ENVIRONMENT" required:"true"`
	Host        string    `envconfig:"HOST" required:"true"`
	Port        int       `envconfig:"PORT" required:"true"`
	LogFile     string    `envconfig:"LOG_FILE"`
	// Token authorizes the owner's window as the user agent; empty disables it.
	Token string `envconfig:"TOKEN"`
	// TemplatesPath overrides the embedded templates.yaml; empty uses the embedded one.
	TemplatesPath string `envconfig:"TEMPLATES_PATH"`
	// StateDir is the folder of the built-in agents' sessions; empty means the working directory.
	StateDir string `envconfig:"DEPLOY_STATE"`
}

func (a App) String() string {
	return fmt.Sprintf("{environment: %s, host: %s, port: %d}", a.Environment, a.Host, a.Port)
}

type SQLite struct {
	Path string `envconfig:"SQLITE_PATH" required:"true"`
}

func (s SQLite) String() string { return s.Path }

type Codex struct {
	Binary         string        `envconfig:"CODEX_BINARY" default:"codex"`
	RequestTimeout time.Duration `envconfig:"CODEX_REQUEST_TIMEOUT" default:"10s"`
}

type Claude struct {
	Binary string `envconfig:"CLAUDE_BINARY" default:"claude"`
	// SessionsDir is Claude Code's registry of running sessions; empty means ~/.claude/sessions.
	SessionsDir string `envconfig:"CLAUDE_SESSIONS_DIR"`
}

func (c Codex) String() string {
	return fmt.Sprintf("{binary: %s, request_timeout: %s}", c.Binary, c.RequestTimeout)
}

type TimeoutChecker struct {
	Interval time.Duration `envconfig:"TIMEOUT_CHECK_INTERVAL" required:"true"`
}

func (t TimeoutChecker) String() string { return t.Interval.String() }

// Telegram is off while Token is empty. Master is the built-in agent that
// answers the owner's chat and stands behind the master-arrow address.
type Telegram struct {
	Host           string         `envconfig:"TELEGRAM_HOST" default:"https://api.telegram.org"`
	Token          string         `envconfig:"TELEGRAM_TOKEN"`
	RequestTimeout time.Duration  `envconfig:"TELEGRAM_REQUEST_TIMEOUT" default:"35s"`
	PollTimeout    time.Duration  `envconfig:"TELEGRAM_POLL_TIMEOUT" default:"25s"`
	OwnerID        int64          `envconfig:"TELEGRAM_OWNER_ID"`
	Master         types.AgentKey `envconfig:"TELEGRAM_MASTER" default:"arrow-claude"`
}

// Enabled reports whether Telegram is configured; otherwise its messages wait in pending.
func (t Telegram) Enabled() bool { return t.Token != "" && t.OwnerID != 0 }

// Validate rejects a master that is not a built-in agent.
func (t Telegram) Validate() error {
	if !t.Master.IsBuiltin() {
		return errtrace.New("TELEGRAM_MASTER must be arrow-codex or arrow-claude")
	}
	return nil
}

func (t Telegram) String() string {
	return fmt.Sprintf(
		"{enabled: %t, master: %s, host: %s, request_timeout: %s, poll_timeout: %s}",
		t.Enabled(),
		t.Master,
		t.Host,
		t.RequestTimeout,
		t.PollTimeout,
	)
}
