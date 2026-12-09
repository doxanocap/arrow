package install

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

var homeSubdirs = []string{"data", "logs", "previous", "launchd"}

// ensureHome creates the Arrow home and a default config.env when they are
// missing. An existing config.env keeps its values; only a loose mode is fixed.
func ensureHome(arrowDir string) (created bool, err error) {
	if err := os.MkdirAll(arrowDir, 0o700); err != nil {
		return false, err
	}
	for _, name := range homeSubdirs {
		if err := os.MkdirAll(filepath.Join(arrowDir, name), 0o700); err != nil {
			return false, err
		}
	}
	path := filepath.Join(arrowDir, "config.env")
	info, err := os.Stat(path)
	if err == nil {
		if info.Mode().Perm()&0o077 != 0 {
			return false, os.Chmod(path, 0o600)
		}
		return false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	port := home.DefaultPort
	if env := os.Getenv("ARROW_PORT"); env != "" {
		n, convErr := strconv.Atoi(env)
		if convErr != nil || n < 1024 || n > 65535 {
			return false, errors.New("ARROW_PORT must be a number from 1024 to 65535")
		}
		port = env
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return false, err
	}
	content := fmt.Sprintf(`ENVIRONMENT=dev
HOST=%s
PORT=%s
TOKEN=%s
SQLITE_PATH=%s
CODEX_BINARY=codex
CODEX_REQUEST_TIMEOUT=10s
CLAUDE_BINARY=claude
CLAUDE_SESSIONS_DIR=
TIMEOUT_CHECK_INTERVAL=5s
TELEGRAM_HOST=https://api.telegram.org
TELEGRAM_TOKEN=
TELEGRAM_REQUEST_TIMEOUT=35s
TELEGRAM_POLL_TIMEOUT=25s
TELEGRAM_OWNER_ID=
TELEGRAM_MASTER=
`, home.DefaultHost, port, hex.EncodeToString(raw), filepath.Join(arrowDir, "data", "arrow.db"))
	return true, writeFileAtomic(path, []byte(content), 0o600)
}

// findClient looks for an agent executable and keeps the path as found:
// claude is a symlink into a version folder that changes on its own updates.
func findClient(name, configured string) string {
	if filepath.IsAbs(configured) {
		if info, err := os.Stat(configured); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return configured
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	user, _ := os.UserHomeDir()
	for _, dir := range []string{
		filepath.Join(user, ".local", "bin"),
		filepath.Join(user, ".claude", "local"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path
		}
	}
	return ""
}

// recordClients stores the absolute paths of claude and codex in config.env,
// because launchd starts the server with a short PATH. It returns the paths.
func recordClients() (claude, codex string, err error) {
	values, err := home.ReadConfig()
	if err != nil {
		return "", "", err
	}
	claude = findClient("claude", values["CLAUDE_BINARY"])
	codex = findClient("codex", values["CODEX_BINARY"])
	updates := map[string]string{}
	if claude != "" && values["CLAUDE_BINARY"] != claude {
		updates["CLAUDE_BINARY"] = claude
	}
	if codex != "" && values["CODEX_BINARY"] != codex {
		updates["CODEX_BINARY"] = codex
	}
	if len(updates) > 0 {
		err = home.WriteConfig(updates)
	}
	return claude, codex, err
}

// launchPath is the PATH the server gets: the folders of both agents first.
func launchPath(claude, codex string) []string {
	var dirs []string
	seen := map[string]bool{}
	for _, d := range []string{filepath.Dir(claude), filepath.Dir(codex), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		if d != "." && d != "" && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// installPath is where the installed binary lives.
func installPath() (string, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("user home folder not found")
	}
	return filepath.Join(user, ".local", "bin", "arrow"), nil
}

// serverReady asks the server for its status as the owner would.
func serverReady(ctx context.Context) error {
	client, err := engine.New(home.LocalConnection(), 3*time.Second)
	if err != nil {
		return err
	}
	defer client.Close()
	if key, problem := (command.SessionIdentity{Harness: command.OwnerHarness, ID: home.OwnerToken()}).Header(); problem == nil {
		client.SetIdentity(key, home.ClientVersion)
	}
	_, err = client.Status(ctx)
	return err
}

func oneLineErr(err error) string { return terminal.OneLine(strings.TrimSpace(err.Error())) }
