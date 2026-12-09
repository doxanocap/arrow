package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const readyTimeout = 25 * time.Second

var dbFiles = []string{"arrow.db", "arrow.db-wal", "arrow.db-shm"}

// runUpdate brings this Mac in line with the binary and, when ARROW_SOURCE has
// a newer release, replaces the binary too. It can be repeated safely: on a
// clean Mac it is the first installation.
func runUpdate(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) int {
	f := flag.NewFlagSet("update", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	yes := f.Bool("yes", false, "")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return emitFailure(diag, usageFailure("update accepts only --yes"))
	}
	if err := updateInstall(ctx, *yes, in, out); err != nil {
		return emitFailure(diag, &failure{Kind: "update_failed", Message: err.Error(), code: exitFailure})
	}
	return 0
}

func updateInstall(ctx context.Context, yes bool, in io.Reader, out io.Writer) error {
	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }

	home, err := arrowHome()
	if err != nil {
		return err
	}
	created, err := ensureHome(home)
	if err != nil {
		return fmt.Errorf("cannot prepare %s: %w", home, err)
	}
	if created {
		say("Created %s and config.env.", home)
	}
	claude, codex, err := recordClients()
	if err != nil {
		return fmt.Errorf("cannot record client paths: %w", err)
	}
	binary, err := installPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		return err
	}

	// 1. The new binary: a newer release from ARROW_SOURCE, or this binary
	// itself when nothing is installed yet.
	newBinary, newVersion := "", clientVersion
	raw := os.Getenv("ARROW_SOURCE")
	if raw == "" {
		raw = clientSource
	}
	if raw != "" {
		source, err := newUpdateSource(raw)
		if err != nil {
			return err
		}
		latest, err := source.latest(ctx)
		if err != nil {
			return err
		}
		if versionNewer(latest, clientVersion) {
			newBinary, err = source.fetchBinary(ctx, latest, filepath.Dir(binary))
			if err != nil {
				return err
			}
			newVersion = latest
			say("Downloaded version %s, checksum matches.", latest)
		}
	}
	if newBinary == "" {
		if _, err := os.Stat(binary); errors.Is(err, os.ErrNotExist) {
			if newBinary, err = copySelf(filepath.Dir(binary)); err != nil {
				return fmt.Errorf("cannot install the binary: %w", err)
			}
		}
	}
	defer func() {
		if newBinary != "" {
			_ = os.Remove(newBinary)
		}
	}()

	job := newLaunchdJob(home)
	loaded, pid := job.state(ctx)
	oldPlist, _ := os.ReadFile(job.plist)
	ready := loaded && pid > 0 && serverReady(ctx) == nil
	plistFresh := false
	if newBinary == "" {
		// No binary change: only the job description may differ.
		if err := job.writePlist(binary, launchPath(claude, codex)); err != nil {
			return err
		}
		fresh, _ := os.ReadFile(job.plist)
		plistFresh = bytes.Equal(oldPlist, fresh)
		if ready && plistFresh {
			return finishUpdate(ctx, say, newVersion, false)
		}
	}

	// 2. A running claude -p turn is cut by the restart: ask first.
	if loaded && pid > 0 && claudeTurnRunning() && !yes {
		if !confirmRestart(in, out) {
			return errors.New("update cancelled: a claude -p turn is running; try later or run arrow update --yes")
		}
	}

	// 3. Stop, copy the database, replace the binary, start, check.
	hadBinary := fileExists(binary)
	if err := job.stop(ctx); err != nil {
		return fmt.Errorf("cannot stop the server: %w", err)
	}
	backedUp, err := backupDatabase(home)
	if err != nil {
		return fmt.Errorf("cannot save the database copy: %w", err)
	}
	swapped := false
	if newBinary != "" {
		if err := swapBinary(binary, newBinary); err != nil {
			_ = restoreAfterFailure(ctx, job, home, binary, false, backedUp, hadBinary && loaded)
			return fmt.Errorf("cannot replace the binary: %w", err)
		}
		newBinary, swapped = "", true
	}
	startErr := job.writePlist(binary, launchPath(claude, codex))
	if startErr == nil {
		startErr = job.start(ctx)
	}
	if startErr == nil {
		startErr = waitReady(ctx, readyTimeout)
	}
	if startErr != nil {
		rollbackErr := restoreAfterFailure(ctx, job, home, binary, swapped, backedUp, loaded)
		msg := "the server did not pass the readiness check: " + oneLineErr(startErr) + ". See arrow engine logs."
		if rollbackErr != nil {
			msg += " Rollback did not finish: " + oneLineErr(rollbackErr)
		} else if swapped || backedUp {
			msg += " The previous version and the database copy were restored."
		}
		return errors.New(msg)
	}
	return finishUpdate(ctx, say, newVersion, true)
}

func finishUpdate(ctx context.Context, say func(string, ...any), version string, restarted bool) error {
	changed, err := installSkills()
	if err != nil {
		return fmt.Errorf("the server is running but the skill was not written: %w", err)
	}
	if restarted {
		say("The server is running and ready.")
	} else {
		say("The server is already running; no restart needed.")
	}
	if len(changed) > 0 {
		say("Skill arrow written: %s.", strings.Join(changed, ", "))
	}
	say("Version %s. Check with: arrow version.", version)
	return nil
}

func waitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		if last = serverReady(ctx); last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return last
}

func confirmRestart(in io.Reader, out io.Writer) bool {
	fmt.Fprint(out, "A claude -p turn is running and a restart will cut it off. Continue? [y/N] ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

// backupDatabase replaces previous/ with a copy of the database files. The
// server is stopped, so the copy is consistent. It reports whether a database existed.
func backupDatabase(home string) (bool, error) {
	data, previous := filepath.Join(home, "data"), filepath.Join(home, "previous")
	if err := os.MkdirAll(previous, 0o700); err != nil {
		return false, err
	}
	for _, name := range dbFiles {
		_ = os.Remove(filepath.Join(previous, name))
	}
	found := false
	for _, name := range dbFiles {
		raw, err := os.ReadFile(filepath.Join(data, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if err := writeFileAtomic(filepath.Join(previous, name), raw, 0o600); err != nil {
			return false, err
		}
		found = true
	}
	return found, nil
}

func restoreDatabase(home string) error {
	data, previous := filepath.Join(home, "data"), filepath.Join(home, "previous")
	for _, name := range dbFiles {
		_ = os.Remove(filepath.Join(data, name))
	}
	for _, name := range dbFiles {
		raw, err := os.ReadFile(filepath.Join(previous, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(data, name), raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// swapBinary moves the old binary to arrow.prev and renames the new file over
// the path. The running file is never overwritten in place.
func swapBinary(binary, fresh string) error {
	prev := binary + ".prev"
	hadOld := fileExists(binary)
	if hadOld {
		_ = os.Remove(prev)
		if err := os.Rename(binary, prev); err != nil {
			return err
		}
	}
	if err := os.Rename(fresh, binary); err != nil {
		if hadOld {
			_ = os.Rename(prev, binary)
		}
		return err
	}
	return nil
}

// restoreAfterFailure returns the previous binary and database and, when a
// server was running before, starts it again.
func restoreAfterFailure(ctx context.Context, job launchdJob, home, binary string, swapped, backedUp, wasRunning bool) error {
	_ = job.stop(ctx)
	if swapped {
		if err := os.Rename(binary+".prev", binary); err != nil && fileExists(binary+".prev") {
			return err
		}
	}
	if backedUp {
		if err := restoreDatabase(home); err != nil {
			return err
		}
	}
	if wasRunning {
		if err := job.start(ctx); err != nil {
			return err
		}
		return waitReady(ctx, readyTimeout)
	}
	return nil
}

func copySelf(dir string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(self)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".arrow-new-*")
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
