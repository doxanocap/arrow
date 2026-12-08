package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

const (
	logTailBytes = 128 << 10
	logTailLines = 300
)

// systemState is read from the active release files, not through the launcher:
// the launcher takes the stand lock and would block a concurrent update.
type systemState struct {
	release     string
	builtAt     string
	revision    string
	dirty       bool
	cliSHA      string
	cliMatch    *bool
	statusErr   string
	logs        []logLine
	logErr      string
	timeouts    []engine.Message
	timeoutsErr string
	timeoutsAt  time.Time
	errorsOnly  bool
}

type logLine struct {
	stamp string
	level string
	text  string
	attrs map[string]string
}

type releaseManifest struct {
	Source struct {
		Revision string `json:"git_revision"`
		Dirty    bool   `json:"dirty"`
	} `json:"source"`
	BuiltAt   string `json:"built_at"`
	Artifacts []struct {
		Path string `json:"path"`
		SHA  string `json:"sha256"`
	} `json:"artifacts"`
}

func (w *workspace) readSystem(ctx context.Context, full bool) {
	s := &w.system
	s.statusErr, s.logErr = "", ""
	if err := s.readRelease(); err != nil {
		s.statusErr = err.Error()
	} else {
		s.logs, s.logErr = nil, ""
		if lines, err := readLogTail(filepath.Join(s.release, "engine.log")); err != nil {
			s.logErr = "Журнал сервера недоступен: " + oneLine(err.Error())
		} else {
			s.logs = lines
		}
	}
	if full || time.Since(s.timeoutsAt) >= workspaceRefreshEvery {
		s.timeoutsAt = time.Now()
		s.timeouts, s.timeoutsErr = nil, ""
		result, err := w.client.Timeouts(ctx, engine.Page{Limit: 50})
		var page engine.MessagePage
		if err == nil {
			err = json.Unmarshal(result.Body, &page)
		}
		if err != nil {
			s.timeoutsErr = workspaceError(err)
		} else {
			s.timeouts = page.Messages
		}
	}
}

func (s *systemState) readRelease() error {
	if sourceRoot == "" {
		return errors.New("Сборка без checkout: статус стенда недоступен.")
	}
	var current struct {
		Release string `json:"release"`
	}
	data, err := os.ReadFile(filepath.Join(sourceRoot, "cli", "deploy", ".local", "current.json"))
	if err != nil || json.Unmarshal(data, &current) != nil || current.Release == "" {
		return errors.New("Активная сборка не найдена. Выполните arrow update.")
	}
	s.release = current.Release

	var manifest releaseManifest
	data, err = os.ReadFile(filepath.Join(current.Release, "manifest.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil {
		return errors.New("Описание сборки недоступно.")
	}
	s.builtAt, s.revision, s.dirty = manifest.BuiltAt, manifest.Source.Revision, manifest.Source.Dirty
	if s.cliSHA == "" {
		s.cliSHA = executableSHA()
	}
	s.cliMatch = nil
	for _, artifact := range manifest.Artifacts {
		if strings.HasSuffix(artifact.Path, "/bin/arrow") && s.cliSHA != "" {
			match := artifact.SHA == s.cliSHA
			s.cliMatch = &match
		}
	}
	return nil
}

func executableSHA() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readLogTail(path string) ([]logLine, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	offset := max(0, info.Size()-logTailBytes)
	data := make([]byte, info.Size()-offset)
	if _, err := f.ReadAt(data, offset); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	raw := strings.Split(string(data), "\n")
	if offset > 0 && len(raw) > 0 {
		raw = raw[1:]
	}
	var lines []logLine
	for _, line := range raw {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, parseLogLine(line))
		}
	}
	return lines[max(0, len(lines)-logTailLines):], nil
}

// parseLogLine reads slog text output; other lines are kept as they are.
func parseLogLine(line string) logLine {
	attrs := make(map[string]string)
	var order []string
	rest := line
	for rest != "" {
		rest = strings.TrimLeft(rest, " ")
		key, value, ok := strings.Cut(rest, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \"") {
			return logLine{text: oneLine(line)}
		}
		if strings.HasPrefix(value, "\"") {
			end := quotedEnd(value)
			if end < 0 {
				return logLine{text: oneLine(line)}
			}
			unquoted, err := strconv.Unquote(value[:end+1])
			if err != nil {
				return logLine{text: oneLine(line)}
			}
			attrs[key], rest = unquoted, value[end+1:]
		} else {
			attrs[key], rest, _ = strings.Cut(value, " ")
		}
		order = append(order, key)
	}

	result := logLine{level: strings.ToUpper(attrs["level"]), attrs: attrs}
	if t, err := time.Parse(time.RFC3339Nano, attrs["time"]); err == nil {
		result.stamp = t.Local().Format("15:04:05")
	}
	// Access records are frequent; method, path and status are enough to scan them.
	if attrs["msg"] == "http request" && attrs["path"] != "" {
		result.text = oneLine(joinParts(attrs["method"]+" "+attrs["path"], attrs["status"], attrs["client_type"]))
		return result
	}
	parts := []string{attrs["msg"]}
	for _, key := range order {
		if key == "time" || key == "level" || key == "msg" {
			continue
		}
		value, _, _ := strings.Cut(attrs[key], "\n")
		parts = append(parts, key+"="+value)
	}
	result.text = oneLine(strings.Join(parts, " "))
	return result
}

func quotedEnd(value string) int {
	for i := 1; i < len(value); i++ {
		switch value[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// telegramState summarizes the latest polling record in the loaded journal tail.
func (s systemState) telegramState() string {
	for i := len(s.logs) - 1; i >= 0; i-- {
		line := s.logs[i]
		if line.attrs["job"] != "telegram_poll" {
			continue
		}
		reason, _, _ := strings.Cut(line.attrs["error"], "\n")
		if line.level == "ERROR" {
			return "ошибка опроса " + line.stamp + ": " + oneLine(reason)
		}
		return "последний опрос " + line.stamp + " без ошибки"
	}
	return "ошибок опроса в последних записях нет"
}
