package claude

import (
	"os"
	"os/exec"
	"path/filepath"

	"braces.dev/errtrace"
	lru "github.com/hashicorp/golang-lru/v2"

	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
)

const maxWaking = 128

// Client is created even without Claude Code: every call then returns Err.
// arrowTools lets a headless turn run the Arrow CLI: in -p nobody can approve
// a Bash call, so inbox and take would otherwise be denied. The value must
// come before "--" because --allowedTools takes several arguments.
const arrowTools = "Bash(arrow cli *)"

type Client struct {
	binary      string
	sessionsDir string
	err         error
	template    templates.Template
	// waking holds sessions with a running `claude -p --resume` started by Arrow.
	waking *lru.Cache[string, struct{}]
}

func New(cfg config.Claude, template templates.Template) (*Client, error) {
	dir := cfg.SessionsDir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errtrace.Wrap(err)
		}
		dir = filepath.Join(home, ".claude", "sessions")
	}

	waking, err := lru.New[string, struct{}](maxWaking)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	binary, lookErr := exec.LookPath(cfg.Binary)
	if lookErr != nil {
		lookErr = errtrace.Errorf("Claude Code is unavailable: %w", lookErr)
	}

	return &Client{binary: binary, sessionsDir: dir, err: lookErr, template: template, waking: waking}, nil
}

// Err reports why Claude Code cannot be used; nil when it is available.
func (c *Client) Err() error { return c.err }
