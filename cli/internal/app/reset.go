package app

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// homeEntries are the only things Arrow created in its home; anything else a
// person put there stays.
var homeEntries = []string{"config.env", "data", "logs", "previous", "launchd"}

// runReset removes the Arrow state. Only the owner runs it: the skill tells
// agents not to.
func runReset(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) int {
	f := flag.NewFlagSet("reset", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	yes := f.Bool("yes", false, "")
	all := f.Bool("all", false, "")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return emitFailure(diag, usageFailure("reset принимает только --yes и --all"))
	}
	if err := resetInstall(ctx, *yes, *all, in, out); err != nil {
		return emitFailure(diag, &failure{Kind: "reset_failed", Message: err.Error(), code: exitFailure})
	}
	return 0
}

func resetInstall(ctx context.Context, yes, all bool, in io.Reader, out io.Writer) error {
	home, err := arrowHome()
	if err != nil {
		return err
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return errors.New("домашняя папка пользователя не найдена")
	}
	if home == user || home == "/" || home == filepath.Dir(user) {
		return errors.New("ARROW_HOME указывает на недопустимую папку")
	}
	backup := filepath.Join(user, ".arrow-backup")
	binary, _ := installPath()

	fmt.Fprintln(out, "Будет удалено:")
	fmt.Fprintf(out, "  - задача launchd %s\n", newLaunchdJob(home).label)
	for _, name := range homeEntries {
		if _, err := os.Stat(filepath.Join(home, name)); err == nil {
			fmt.Fprintf(out, "  - %s\n", filepath.Join(home, name))
		}
	}
	fmt.Fprintf(out, "Копия базы останется в %s (одна последняя).\n", backup)
	if all {
		fmt.Fprintf(out, "С --all также: %s, %s.prev и скилл arrow в ~/.claude и ~/.codex.\n", binary, binary)
	} else {
		fmt.Fprintln(out, "Бинарник и скилл остаются. После сброса arrow update создаст чистую установку.")
	}
	if !yes {
		fmt.Fprint(out, "Введите слово reset, чтобы продолжить: ")
		line, _ := bufio.NewReader(in).ReadString('\n')
		if strings.TrimSpace(line) != "reset" {
			return errors.New("сброс отменён")
		}
	}

	if err := newLaunchdJob(home).stop(ctx); err != nil {
		return fmt.Errorf("не удалось остановить сервер: %w", err)
	}
	if err := backupToHome(filepath.Join(home, "data"), backup); err != nil {
		return fmt.Errorf("копия базы не создана, сброс остановлен: %w", err)
	}
	for _, name := range homeEntries {
		if err := os.RemoveAll(filepath.Join(home, name)); err != nil {
			return err
		}
	}
	_ = os.Remove(home) // only when empty
	fmt.Fprintln(out, "Данные Arrow удалены.")

	if all {
		_ = os.Remove(binary + ".prev")
		for _, client := range removeSkills() {
			fmt.Fprintf(out, "Скилл arrow удалён: %s.\n", client)
		}
		if err := os.Remove(binary); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Fprintf(out, "Бинарник удалён: %s.\n", binary)
	}
	return nil
}

// backupToHome keeps one copy of the database files in dir, replacing the previous one.
func backupToHome(dataDir, dir string) error {
	found := false
	for _, name := range dbFiles {
		if fileExists(filepath.Join(dataDir, name)) {
			found = true
		}
	}
	if !found {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, name := range dbFiles {
		_ = os.Remove(filepath.Join(dir, name))
	}
	for _, name := range dbFiles {
		raw, err := os.ReadFile(filepath.Join(dataDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(dir, name), raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}
