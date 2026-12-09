// Package workdir keeps Arrow's files in a project folder out of Git.
package workdir

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// EnsureIgnore leaves Git's global settings and tracked files untouched.
func EnsureIgnore() (func() error, error) {
	legacy := filepath.Join(".arrow", ".gitignore")
	old, err := os.ReadFile(legacy)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	hasLegacy := err == nil
	if hasLegacy && string(old) != "*\n" {
		return nil, errors.New(".arrow/.gitignore contains user rules; cannot remove it automatically")
	}
	cleanup := func() error {
		if !hasLegacy {
			return nil
		}
		current, err := os.ReadFile(legacy)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, old) {
			return errors.New(".arrow/.gitignore changed during registration")
		}
		return os.Remove(legacy)
	}

	root, err := gitOutput("rev-parse", "--show-toplevel")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && bytes.Contains(exit.Stderr, []byte("not a git repository")) {
			return cleanup, nil
		}
		return nil, fmt.Errorf("cannot locate Git worktree: %w", err)
	}
	trackedConfig, err := gitTracked(".arrow/config.yaml")
	if err != nil {
		return nil, err
	}
	if trackedConfig {
		return nil, errors.New(".arrow/config.yaml is already tracked by Git")
	}
	if hasLegacy {
		trackedIgnore, err := gitTracked(legacy)
		if err != nil {
			return nil, err
		}
		if trackedIgnore {
			return nil, errors.New(".arrow/.gitignore is tracked by Git; cannot remove it automatically")
		}
	}
	finalize := func() error {
		if err := cleanup(); err != nil {
			return err
		}
		check := exec.Command("git", "check-ignore", "-q", "--no-index", "--", ".arrow/config.yaml")
		if err := check.Run(); err != nil {
			if hasLegacy {
				if restoreErr := os.WriteFile(legacy, old, 0600); restoreErr != nil {
					return errors.Join(err, restoreErr)
				}
			}
			return fmt.Errorf("Git does not exclude .arrow/config.yaml: %w", err)
		}
		return nil
	}

	if !hasLegacy {
		check := exec.Command("git", "check-ignore", "-q", "--no-index", "--", ".arrow/config.yaml")
		if err := check.Run(); err == nil {
			return cleanup, nil
		} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			return nil, fmt.Errorf("cannot check Git exclusion: %w", err)
		}
	}

	path, err := gitOutput("rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(root, cwd)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, errors.New("workspace is outside its Git worktree")
	}
	pattern := filepath.ToSlash(filepath.Join(relative, ".arrow"))
	if strings.ContainsAny(pattern, "\r\n") {
		return nil, errors.New("workspace path cannot be represented in Git exclusion")
	}
	pattern = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(pattern)
	pattern = "/" + pattern + "/"

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(content), "\n") {
		if line == pattern {
			return finalize, nil
		}
	}
	if _, err := file.Seek(0, 2); err != nil {
		return nil, err
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		if _, err := file.WriteString("\n"); err != nil {
			return nil, err
		}
	}
	if _, err := file.WriteString(pattern + "\n"); err != nil {
		return nil, err
	}
	return finalize, nil
}

func gitOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func gitTracked(path string) (bool, error) {
	cmd := exec.Command("git", "ls-files", "--error-unmatch", "--", path)
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("cannot check tracked Git files: %w", err)
	}
	return true, nil
}
