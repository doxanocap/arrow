package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// config.env keeps install-level settings as literal KEY=value lines; the
// window changes only the Telegram keys and never prints values.
func readConfig() (map[string]string, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("config.env не найден. Выполните arrow update.")
	}
	values := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			values[strings.TrimSpace(key)] = value
		}
	}
	return values, scanner.Err()
}

// writeConfig replaces the given keys in place, appends missing ones and keeps
// comments and other keys; the file is swapped atomically with mode 0600.
func writeConfig(updates map[string]string) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("config.env не найден. Выполните arrow update.")
	}
	for key, value := range updates {
		if strings.ContainsAny(key+value, "\r\n") {
			return fmt.Errorf("значение %s содержит перевод строки", key)
		}
	}

	written := map[string]bool{}
	var out strings.Builder
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		key, _, ok := strings.Cut(strings.TrimSpace(line), "=")
		key = strings.TrimSpace(key)
		value, update := updates[key]
		if ok && update && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			if !written[key] {
				fmt.Fprintf(&out, "%s=%s\n", key, value)
				written[key] = true
			}
			continue
		}
		out.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			out.WriteString("\n")
		}
	}
	for _, key := range []string{"TELEGRAM_TOKEN", "TELEGRAM_OWNER_ID", "TELEGRAM_MASTER"} {
		if value, ok := updates[key]; ok && !written[key] {
			fmt.Fprintf(&out, "%s=%s\n", key, value)
			written[key] = true
		}
	}
	for key, value := range updates {
		if !written[key] {
			fmt.Fprintf(&out, "%s=%s\n", key, value)
		}
	}

	staged, err := os.CreateTemp(filepath.Dir(path), ".config.env.*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	if err := staged.Chmod(0o600); err != nil {
		staged.Close()
		return err
	}
	if _, err := staged.WriteString(out.String()); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Sync(); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	return os.Rename(staged.Name(), path)
}

// defaultMaster prefers Claude and falls back to Codex when Claude is missing.
func defaultMaster(config map[string]string) string {
	claude := config["CLAUDE_BINARY"]
	if claude == "" {
		claude = "claude"
	}
	if _, err := exec.LookPath(claude); err == nil {
		return "arrow-claude"
	}
	return "arrow-codex"
}

// restartConfirm is the question Settings asks before restarting the server.
type restartConfirm struct {
	open       bool
	claudeTurn bool
}

// claudeTurnRunning reports a background claude -p turn, which a restart cuts off.
func claudeTurnRunning() bool {
	return exec.Command("pgrep", "-f", "claude -p").Run() == nil
}

// restartFromSettings asks first, then restarts and rereads the server.
func (w *workspace) restartFromSettings(ctx context.Context) {
	if !w.restart.open {
		w.restart = restartConfirm{open: true, claudeTurn: claudeTurnRunning()}
		return
	}
	w.restart = restartConfirm{}
	if err := restartServer(ctx); err != nil {
		w.notice = err.Error()
		return
	}
	w.refresh(ctx)
	w.readSystem(ctx, true)
	w.notice = "Сервер перезапущен."
}

// restartServer applies config.env by restarting the launchd job. The window
// has already asked about running claude -p turns, so no second question is
// put to the terminal; only the reason is shown on failure.
func restartServer(ctx context.Context) error {
	home, err := arrowHome()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := controlEngine(ctx, newLaunchdJob(home), "restart", true, strings.NewReader(""), &out); err != nil {
		return errors.New("Перезапуск не удался: " + oneLine(err.Error()) + ". Повторите arrow engine restart.")
	}
	return nil
}
