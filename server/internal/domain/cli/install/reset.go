package install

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
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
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
		return command.EmitFailure(diag, command.UsageFailure("reset accepts only --yes and --all"))
	}
	if err := resetInstall(ctx, *yes, *all, in, out); err != nil {
		return command.EmitFailure(diag, &command.Failure{Kind: "reset_failed", Message: err.Error(), Code: command.ExitFailure})
	}
	return 0
}

func resetInstall(ctx context.Context, yes, all bool, in io.Reader, out io.Writer) error {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return err
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return errors.New("user home folder not found")
	}
	if arrowDir == user || arrowDir == "/" || arrowDir == filepath.Dir(user) {
		return errors.New("ARROW_HOME points to an unsafe folder")
	}
	backup := filepath.Join(user, ".arrow-backup")
	binary, _ := installPath()

	fmt.Fprintln(out, "Will be deleted:")
	fmt.Fprintf(out, "  - launchd job %s\n", newLaunchdJob(arrowDir).label)
	for _, name := range homeEntries {
		if _, err := os.Stat(filepath.Join(arrowDir, name)); err == nil {
			fmt.Fprintf(out, "  - %s\n", filepath.Join(arrowDir, name))
		}
	}
	fmt.Fprintf(out, "A database copy named arrow-reset-<date>-<time>.db will be kept in %s.\n", backup)
	if all {
		fmt.Fprintf(out, "With --all also: %s, %s.prev and the arrow skill in ~/.claude and ~/.codex.\n", binary, binary)
	} else {
		fmt.Fprintln(out, "The binary and the skill stay. After the reset, arrow update makes a clean install.")
	}
	if !yes {
		fmt.Fprint(out, "Type reset to continue: ")
		line, _ := bufio.NewReader(in).ReadString('\n')
		if strings.TrimSpace(line) != "reset" {
			return errors.New("reset cancelled")
		}
	}

	if err := newLaunchdJob(arrowDir).stop(ctx); err != nil {
		return fmt.Errorf("cannot stop the server: %w", err)
	}
	copyPath, err := backupToHome(filepath.Join(arrowDir, "data"), backup, time.Now())
	if err != nil {
		return fmt.Errorf("database copy not created, reset stopped: %w", err)
	}
	for _, name := range homeEntries {
		if err := os.RemoveAll(filepath.Join(arrowDir, name)); err != nil {
			return err
		}
	}
	_ = os.Remove(arrowDir) // only when empty
	fmt.Fprintln(out, "Arrow data deleted.")
	if copyPath != "" {
		fmt.Fprintf(out, "Database copy: %s\n", copyPath)
	}

	if all {
		_ = os.Remove(binary + ".prev")
		for _, client := range removeSkills() {
			fmt.Fprintf(out, "Skill arrow removed: %s.\n", client)
		}
		if err := os.Remove(binary); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Fprintf(out, "Binary removed: %s.\n", binary)
	}
	return nil
}

// backupToHome writes the database files to dir as arrow-reset-YYYYMMDD-HHMMSS.db
// (with the -wal and -shm files beside it). It never replaces an existing copy
// and returns the path of the .db file, or "" when there was no database.
func backupToHome(dataDir, dir string, now time.Time) (string, error) {
	found := false
	for _, name := range dbFiles {
		if fileExists(filepath.Join(dataDir, name)) {
			found = true
		}
	}
	if !found {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stem := "arrow-reset-" + now.Format("20060102-150405")
	base := stem
	for n := 1; fileExists(filepath.Join(dir, base+".db")); n++ {
		base = fmt.Sprintf("%s-%d", stem, n)
	}
	for _, name := range dbFiles {
		raw, err := os.ReadFile(filepath.Join(dataDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		target := filepath.Join(dir, base+strings.TrimPrefix(name, "arrow"))
		if err := writeFileAtomic(target, raw, 0o600); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, base+".db"), nil
}
