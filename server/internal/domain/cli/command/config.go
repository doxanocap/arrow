package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/doxanocap/arrow/server/internal/domain/cli/workdir"
)

type workspaceConfig struct {
	Output         outputFormat
	LegacyIdentity bool
}

func lockWorkspace() (func(), error) {
	if err := os.MkdirAll(".arrow", 0700); err != nil {
		return nil, errors.New("cannot prepare workspace")
	}

	dir, err := os.Open(".arrow")
	if err != nil {
		return nil, errors.New("cannot open workspace")
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		dir.Close()
		return nil, errors.New("workspace registration is already in progress")
	}

	return func() {
		_ = syscall.Flock(int(dir.Fd()), syscall.LOCK_UN)
		_ = dir.Close()
	}, nil
}

func readWorkspace() (workspaceConfig, error) {
	var cfg workspaceConfig
	file, err := os.Open(filepath.Join(".arrow", "config.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return workspaceConfig{Output: outputText}, nil
	}
	if err != nil {
		return cfg, err
	}
	defer file.Close()
	inAgent := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indented := strings.HasPrefix(line, "  ")
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			return cfg, errors.New("invalid config")
		}
		value = strings.TrimSpace(value)
		if !indented && key == "agent" && value == "" {
			inAgent = true
			continue
		}
		if !indented {
			inAgent = false
		}
		if strings.HasPrefix(value, "\"") {
			var decoded string
			if json.Unmarshal([]byte(value), &decoded) != nil {
				return cfg, errors.New("invalid config string")
			}
			value = decoded
		} else if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") && len(value) >= 2 {
			value = strings.ReplaceAll(value[1:len(value)-1], "''", "'")
		}
		switch {
		case !indented && key == "engine_url":
			// Older workspace files selected a different server per directory.
			continue
		case !indented && key == "output":
			cfg.Output = outputFormat(value)
		case indented && inAgent && (key == "id" || key == "session_id" || key == "role"):
			// Older configs included the identity of one agent in the directory.
			cfg.LegacyIdentity = true
			continue
		default:
			return cfg, errors.New("unknown config field")
		}
	}
	if err := scanner.Err(); err != nil {
		return cfg, err
	}
	if cfg.Output != outputText && cfg.Output != outputJSON {
		return cfg, errors.New("incomplete config")
	}
	return cfg, nil
}

func saveWorkspace(cfg workspaceConfig) error {
	dir := ".arrow"
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	removeLegacyIgnore, err := workdir.EnsureIgnore()
	if err != nil {
		return err
	}
	if err := removeLegacyIgnore(); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	contents := fmt.Sprintf("output: %s\n", cfg.Output)
	if _, err = io.WriteString(file, contents); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "config.yaml"))
}
