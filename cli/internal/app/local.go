package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// Set by the CLI Makefile so an installed binary can find its source checkout.
var sourceRoot string
var clientVersion = "dev"

const localHelp = `Управление местным dev-стендом:
  arrow update
  arrow deploy build [--runtime native|docker]
  arrow deploy up [--codex-binary PATH] [--runtime native|docker]
  arrow deploy down [--runtime native|docker]
  arrow engine logs [--runtime native|docker]
  arrow engine restart
  arrow engine status [--runtime native|docker]
  arrow status [--runtime native|docker]

deploy up собирает изменения и перезапускает свой стенд, сохраняя данные.
update устанавливает CLI и запускает обновлённый сервер с прежней базой SQLite.
deploy build только собирает. engine restart применяет config.env без пересборки.
Команды deploy обслуживают только dev на этом компьютере; публикации в prod нет.
Для этих команд нужен checkout Arrow; --root PATH выбирает его явно.
`

// Management is a thin entry into the existing local launcher, not a second one.
func runLocal(ctx context.Context, args []string, output, diagnostic io.Writer) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	name := args[0]
	if name != "deploy" && name != "engine" && name != "status" && name != "update" {
		return false, 0
	}
	action, rest := name, args[1:]
	if name == "update" {
		action = "install"
	}
	if name == "deploy" || name == "engine" {
		if len(rest) == 0 || rest[0] == "--help" || rest[0] == "help" {
			_, err := io.WriteString(output, localHelp)
			if err != nil {
				return true, exitFailure
			}
			return true, 0
		}
		action, rest = rest[0], rest[1:]
	}
	valid := name == "deploy" && (action == "up" || action == "down" || action == "build") || name == "engine" && (action == "logs" || action == "status" || action == "restart") || name == "status" || name == "update"
	if !valid {
		return true, emitFailure(diagnostic, usageFailure("unknown management command; use arrow --help"))
	}
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	root := f.String("root", "", "")
	run := f.String("runtime", "native", "")
	binary := os.Getenv("CODEX_BINARY")
	if name == "deploy" && (action == "up" || action == "build") {
		f.StringVar(&binary, "codex-binary", binary, "")
	}
	if err := f.Parse(rest); errors.Is(err, flag.ErrHelp) {
		_, err = io.WriteString(output, localHelp)
		if err != nil {
			return true, exitFailure
		}
		return true, 0
	} else if err != nil || f.NArg() != 0 || (*run != "native" && *run != "docker") {
		return true, emitFailure(diagnostic, usageFailure("invalid management arguments; use arrow --help"))
	}
	if (name == "update" || action == "restart") && *run != "native" {
		return true, emitFailure(diagnostic, usageFailure("update and restart run on the host"))
	}
	if *run == "native" && runtime.GOOS != "darwin" {
		return true, emitFailure(diagnostic, usageFailure("native stand management requires macOS"))
	}
	checkout := findCheckout(*root)
	if checkout == "" {
		return true, emitFailure(diagnostic, usageFailure("Arrow checkout not found; use --root PATH"))
	}
	if *run == "docker" {
		action = "docker-" + action
	}
	cmd := exec.Command("/bin/bash", filepath.Join(checkout, "cli", "deploy", "local", "stand.sh"), action)
	cmd.Dir = checkout
	cmd.Env = launcherEnv(binary)
	cmd.Stdout, cmd.Stderr = output, diagnostic
	// Interrupt the launcher, allowing its own bounded cleanup and rollback.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cmd.Start(); err != nil {
		return true, emitFailure(diagnostic, &failure{Kind: "launcher_error", Message: "cannot start local launcher", code: exitFailure})
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Signal(os.Interrupt)
		case <-done:
		}
	}()
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return true, exit.ExitCode()
		}
		return true, emitFailure(diagnostic, &failure{Kind: "launcher_error", Message: "local launcher interrupted or failed", code: exitFailure})
	}
	return true, 0
}

// launcherEnv leaves the development profile and process logic to the launcher.
func launcherEnv(binary string) []string {
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if key != "DEPLOY_ENV" && key != "CODEX_BINARY" && key != "DEPLOY_STATE" && key != "ARROW_DEPLOY_STATE" {
			env = append(env, value)
		}
	}
	env = append(env, "DEPLOY_ENV=dev")
	if executable, err := os.Executable(); err == nil {
		env = append(env, "ARROW_CLI_EXECUTABLE="+executable)
	}
	if binary != "" {
		env = append(env, "CODEX_BINARY="+binary)
	}
	return env
}

func findCheckout(explicit string) string {
	if explicit != "" {
		absolute, err := filepath.Abs(explicit)
		if err == nil {
			if _, err := os.Stat(filepath.Join(absolute, "cli", "deploy", "local", "stand.sh")); err == nil {
				return absolute
			}
		}
		return ""
	}
	cwd, _ := os.Getwd()
	executable, _ := os.Executable()
	for _, candidate := range []string{sourceRoot, filepath.Dir(executable), cwd} {
		for candidate != "" {
			if _, err := os.Stat(filepath.Join(candidate, "cli", "deploy", "local", "stand.sh")); err == nil {
				return candidate
			}
			parent := filepath.Dir(candidate)
			if parent == candidate {
				break
			}
			candidate = parent
		}
	}
	return ""
}

// localConnection resolves the endpoint of the installed release.
func localConnection() string {
	values := nativeRuntime()
	if values["HOST"] == "127.0.0.1" && values["PORT"] != "" {
		return "http://127.0.0.1:" + values["PORT"]
	}
	if strings.HasPrefix(values["ARROW_LISTEN"], "127.0.0.1:") {
		return "http://" + values["ARROW_LISTEN"]
	}
	return "http://127.0.0.1:8090"
}

func nativeRuntime() map[string]string {
	data := []byte(installedConnection)
	var current struct {
		Release string `json:"release"`
	}
	if sourceRoot != "" {
		state := filepath.Join(sourceRoot, "cli", "deploy", ".local", "current.json")
		b, err := os.ReadFile(state)
		if err == nil && json.Unmarshal(b, &current) == nil && current.Release != "" {
			if active, err := os.ReadFile(filepath.Join(current.Release, "runtime.json")); err == nil {
				data = active
			}
		}
	}
	var values map[string]string
	if json.Unmarshal(data, &values) != nil {
		return nil
	}

	return values
}
