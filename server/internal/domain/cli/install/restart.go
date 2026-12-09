package install

import (
	"bytes"
	"context"
	"os/exec"
	"strings"

	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// ClaudeTurnRunning reports a background claude -p turn, which a restart cuts off.
func ClaudeTurnRunning() bool {
	return exec.Command("pgrep", "-f", "claude -p").Run() == nil
}

// RestartServer applies config.env by restarting the launchd job. The window
// has already asked about running claude -p turns, so no second question is
// put to the terminal; only the reason is shown on failure.
func RestartServer(ctx context.Context) error {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := controlEngine(ctx, newLaunchdJob(arrowDir), "restart", true, strings.NewReader(""), &out); err != nil {
		return withMessage(err, "Restart failed: "+terminal.OneLine(err.Error())+". Repeat arrow engine restart.")
	}
	return nil
}
