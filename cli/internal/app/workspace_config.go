package app

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The launcher keeps install-level settings in config.env as literal KEY=value
// lines; the window changes only the Telegram keys and never prints values.
func configPath() (string, error) {
	if sourceRoot == "" {
		return "", errors.New("Сборка без checkout: config.env недоступен.")
	}
	return filepath.Join(sourceRoot, "cli", "deploy", ".local", "config.env"), nil
}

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

// restartServer applies config.env through the launcher; its output is kept
// out of the alternate screen and only the last line is shown on failure.
func restartServer() error {
	checkout := findCheckout("")
	if checkout == "" {
		return errors.New("Checkout Arrow не найден: выполните arrow engine restart вручную.")
	}
	cmd := exec.Command("/bin/bash", filepath.Join(checkout, "cli", "deploy", "local", "stand.sh"), "restart")
	cmd.Dir = checkout
	cmd.Env = launcherEnv(os.Getenv("CODEX_BINARY"))
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	return errors.New("Перезапуск не удался: " + oneLine(lines[len(lines)-1]) + ". Повторите arrow engine restart.")
}
