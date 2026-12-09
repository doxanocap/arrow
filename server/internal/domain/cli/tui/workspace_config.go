package tui

import (
	"context"

	"github.com/doxanocap/arrow/server/internal/domain/cli/install"
)

// restartConfirm is the question Settings asks before restarting the server.
type restartConfirm struct {
	open       bool
	claudeTurn bool
}

// restartFromSettings asks first, then restarts and rereads the server.
func (w *workspace) restartFromSettings(ctx context.Context) {
	if !w.settingsTab.restart.open {
		w.settingsTab.restart = restartConfirm{open: true, claudeTurn: install.ClaudeTurnRunning()}
		return
	}
	w.settingsTab.restart = restartConfirm{}
	if err := install.RestartServer(ctx); err != nil {
		w.notice = err.Error()
		return
	}
	w.refresh(ctx)
	w.readSystem(ctx, true)
	w.notice = "Server restarted."
}
