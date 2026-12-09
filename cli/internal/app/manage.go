package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const manageHelp = `Управление установленным Arrow:
  arrow update [--yes]            настроить и обновить (источник файлов: ARROW_SOURCE)
  arrow version [--json]          версия, сервер, клиенты, причина сбоя
  arrow reset [--yes] [--all]     сброс; только для владельца
  arrow engine start|stop|restart|logs|status
  arrow engine serve              запуск сервера в этом процессе (так его запускает launchd)

Папка состояния: ~/.arrow, ARROW_HOME переопределяет её.
`

// runManage handles the commands for the installed product. It returns false
// for anything else, so the caller can continue with the other commands.
func runManage(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "update":
		return true, runUpdate(ctx, args[1:], in, out, diag)
	case "version", "status": // status stays as a hidden alias of version
		return true, runVersion(ctx, args[1:], out, diag)
	case "reset":
		return true, runReset(ctx, args[1:], in, out, diag)
	case "engine":
		return true, runEngine(ctx, args[1:], in, out, diag)
	}
	return false, 0
}

func runEngine(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(out, manageHelp)
		return 0
	}
	action, rest := args[0], args[1:]
	f := flag.NewFlagSet("engine "+action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	yes := f.Bool("yes", false, "")
	if err := f.Parse(rest); err != nil || f.NArg() != 0 {
		return emitFailure(diag, usageFailure("неверные аргументы; arrow engine --help"))
	}
	fail := func(err error) int {
		return emitFailure(diag, &failure{Kind: "engine_failed", Message: err.Error(), code: exitFailure})
	}
	if action == "serve" {
		if err := serveEngine(ctx); err != nil {
			return fail(err)
		}
		return 0
	}
	home, err := arrowHome()
	if err != nil {
		return fail(err)
	}
	job := newLaunchdJob(home)
	switch action {
	case "status":
		loaded, pid := job.state(ctx)
		ready := loaded && pid > 0 && serverReady(ctx) == nil
		fmt.Fprintf(out, "loaded=%t pid=%d ready=%t address=%s\n", loaded, pid, ready, localConnection())
		if !ready {
			return exitFailure
		}
		return 0
	case "logs":
		cmd := exec.CommandContext(ctx, "tail", "-n", "50", "-F", filepath.Join(home, "logs", "engine.log"))
		cmd.Stdout, cmd.Stderr = out, diag
		if err := cmd.Run(); err != nil && ctx.Err() == nil {
			return fail(errors.New("журнал недоступен: " + oneLineErr(err)))
		}
		return 0
	case "start", "stop", "restart":
		if err := controlEngine(ctx, job, action, *yes, in, out); err != nil {
			return fail(err)
		}
		return 0
	}
	return emitFailure(diag, usageFailure("неизвестная команда engine; arrow engine --help"))
}

func controlEngine(ctx context.Context, job launchdJob, action string, yes bool, in io.Reader, out io.Writer) error {
	loaded, pid := job.state(ctx)
	if (action == "stop" || action == "restart") && loaded && pid > 0 && claudeTurnRunning() && !yes {
		if !confirmRestart(in, out) {
			return errors.New("отменено: идёт ход claude -p; повторите позже или добавьте --yes")
		}
	}
	if action == "stop" || action == "restart" {
		if err := job.stop(ctx); err != nil {
			return err
		}
	}
	if action == "stop" {
		fmt.Fprintln(out, "Сервер остановлен.")
		return nil
	}
	if action == "start" && loaded && pid > 0 {
		fmt.Fprintln(out, "Сервер уже запущен.")
		return nil
	}
	if _, err := os.Stat(job.plist); err != nil {
		return errors.New("задача не настроена: выполните arrow update")
	}
	if err := job.start(ctx); err != nil {
		return err
	}
	if err := waitReady(ctx, readyTimeout); err != nil {
		return fmt.Errorf("сервер не ответил: %s. Смотрите arrow engine logs", oneLineErr(err))
	}
	fmt.Fprintln(out, "Сервер запущен и отвечает.")
	return nil
}
