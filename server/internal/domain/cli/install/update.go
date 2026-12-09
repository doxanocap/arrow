package install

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

	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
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
		return command.EmitFailure(diag, command.UsageFailure("update accepts only --yes"))
	}
	if err := updateInstall(ctx, *yes, in, out); err != nil {
		return command.EmitFailure(diag, &command.Failure{Kind: "update_failed", Message: err.Error(), Code: command.ExitFailure})
	}
	return 0
}

// installPlan is what updateInstall learns about this Mac before it changes anything.
type installPlan struct {
	arrowDir   string
	binary     string
	searchPath []string
}

// updateInstall prepares the state folder, fetches a newer binary when one is
// available, and restarts the server only when something changed. A failed
// start rolls the binary and the database back.
func updateInstall(ctx context.Context, yes bool, in io.Reader, out io.Writer) error {
	plan, err := prepareInstall(out)
	if err != nil {
		return err
	}

	// 1. The new binary: a newer release from ARROW_SOURCE, or this binary
	// itself when nothing is installed yet.
	newBinary, newVersion, err := fetchNewBinary(ctx, plan.binary, out)
	if err != nil {
		return err
	}
	defer func() {
		if newBinary != "" {
			_ = os.Remove(newBinary)
		}
	}()

	job := newLaunchdJob(plan.arrowDir)
	loaded, pid := job.state(ctx)
	running := loaded && pid > 0
	ready := running && serverReady(ctx) == nil

	if newBinary == "" {
		// No binary change: only the job description may differ.
		unchanged, err := refreshPlist(job, plan)
		if err != nil {
			return err
		}
		if ready && unchanged {
			return finishUpdate(ctx, out, newVersion, false)
		}
	}

	// 2. A running claude -p turn is cut by the restart: ask first.
	if running && ClaudeTurnRunning() && !yes && !confirmRestart(in, out) {
		return errors.New("update cancelled: a claude -p turn is running; try later or run arrow update --yes")
	}

	// 3. Stop, copy the database, replace the binary, start, check.
	if err := applyUpdate(ctx, job, plan, newBinary, loaded); err != nil {
		return err
	}

	return finishUpdate(ctx, out, newVersion, true)
}

// prepareInstall creates the state folder, records the client paths and picks
// the install location of the binary.
func prepareInstall(out io.Writer) (installPlan, error) {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return installPlan{}, err
	}

	created, err := ensureHome(arrowDir)
	if err != nil {
		return installPlan{}, fmt.Errorf("cannot prepare %s: %w", arrowDir, err)
	}
	if created {
		say(out, "Created %s and config.env.", arrowDir)
	}

	claude, codex, err := recordClients()
	if err != nil {
		return installPlan{}, fmt.Errorf("cannot record client paths: %w", err)
	}

	binary, err := installPath()
	if err != nil {
		return installPlan{}, err
	}
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		return installPlan{}, err
	}

	return installPlan{arrowDir: arrowDir, binary: binary, searchPath: launchPath(claude, codex)}, nil
}

// fetchNewBinary downloads a release newer than this binary from ARROW_SOURCE.
// When nothing is installed yet and no release is newer, it copies this binary.
// It returns an empty path when the installed binary stays. The version is the
// one the installation will have.
func fetchNewBinary(ctx context.Context, binary string, out io.Writer) (path, version string, err error) {
	version = home.ClientVersion

	raw := os.Getenv("ARROW_SOURCE")
	if raw == "" {
		raw = home.ClientSource
	}
	if raw != "" {
		source, err := newUpdateSource(raw)
		if err != nil {
			return "", "", err
		}
		latest, err := source.latest(ctx)
		if err != nil {
			return "", "", err
		}
		if versionNewer(latest, home.ClientVersion) {
			path, err = source.fetchBinary(ctx, latest, filepath.Dir(binary))
			if err != nil {
				return "", "", err
			}
			say(out, "Downloaded version %s, checksum matches.", latest)

			return path, latest, nil
		}
	}

	if _, statErr := os.Stat(binary); !errors.Is(statErr, os.ErrNotExist) {
		return "", version, nil
	}

	path, err = copySelf(filepath.Dir(binary))
	if err != nil {
		return "", "", fmt.Errorf("cannot install the binary: %w", err)
	}

	return path, version, nil
}

// refreshPlist rewrites the launchd job description and reports whether it was
// already identical.
func refreshPlist(job launchdJob, plan installPlan) (unchanged bool, err error) {
	before, _ := os.ReadFile(job.plist)
	if err := job.writePlist(plan.binary, plan.searchPath); err != nil {
		return false, err
	}
	after, _ := os.ReadFile(job.plist)

	return bytes.Equal(before, after), nil
}

// applyUpdate stops the server, copies the database, swaps in newBinary (if
// any), starts the server and waits for it. On failure it restores the previous
// binary and database; wasLoaded says whether the job was loaded before.
func applyUpdate(ctx context.Context, job launchdJob, plan installPlan, newBinary string, wasLoaded bool) error {
	hadBinary := fileExists(plan.binary)
	if err := job.stop(ctx); err != nil {
		return fmt.Errorf("cannot stop the server: %w", err)
	}

	backedUp, err := backupDatabase(plan.arrowDir)
	if err != nil {
		return fmt.Errorf("cannot save the database copy: %w", err)
	}

	swapped := false
	if newBinary != "" {
		if err := swapBinary(plan.binary, newBinary); err != nil {
			_ = restoreAfterFailure(ctx, job, plan.arrowDir, plan.binary, false, backedUp, hadBinary && wasLoaded)
			return fmt.Errorf("cannot replace the binary: %w", err)
		}
		swapped = true
	}

	startErr := startAndWait(ctx, job, plan)
	if startErr == nil {
		return nil
	}

	rollbackErr := restoreAfterFailure(ctx, job, plan.arrowDir, plan.binary, swapped, backedUp, wasLoaded)

	return withMessage(errors.Join(startErr, rollbackErr), rollbackMessage(startErr, rollbackErr, swapped || backedUp))
}

// startAndWait writes the job description, starts the job and waits for the server.
func startAndWait(ctx context.Context, job launchdJob, plan installPlan) error {
	if err := job.writePlist(plan.binary, plan.searchPath); err != nil {
		return err
	}
	if err := job.start(ctx); err != nil {
		return err
	}

	return waitReady(ctx, readyTimeout)
}

// rollbackMessage explains a failed start and what the rollback did.
func rollbackMessage(startErr, rollbackErr error, restored bool) string {
	message := "the server did not pass the readiness check: " + oneLineErr(startErr) + ". See arrow engine logs."
	switch {
	case rollbackErr != nil:
		message += " Rollback did not finish: " + oneLineErr(rollbackErr)
	case restored:
		message += " The previous version and the database copy were restored."
	}

	return message
}

func finishUpdate(ctx context.Context, out io.Writer, version string, restarted bool) error {
	changed, err := installSkills()
	if err != nil {
		return fmt.Errorf("the server is running but the skill was not written: %w", err)
	}
	if restarted {
		say(out, "The server is running and ready.")
	} else {
		say(out, "The server is already running; no restart needed.")
	}
	if len(changed) > 0 {
		say(out, "Skill arrow written: %s.", strings.Join(changed, ", "))
	}
	say(out, "Version %s. Check with: arrow version.", version)
	return nil
}

func waitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		if last = serverReady(ctx); last == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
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
func backupDatabase(arrowDir string) (bool, error) {
	data, previous := filepath.Join(arrowDir, "data"), filepath.Join(arrowDir, "previous")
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

func restoreDatabase(arrowDir string) error {
	data, previous := filepath.Join(arrowDir, "data"), filepath.Join(arrowDir, "previous")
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
func restoreAfterFailure(ctx context.Context, job launchdJob, arrowDir, binary string, swapped, backedUp, wasRunning bool) error {
	_ = job.stop(ctx)
	if swapped {
		if err := os.Rename(binary+".prev", binary); err != nil && fileExists(binary+".prev") {
			return err
		}
	}
	if backedUp {
		if err := restoreDatabase(arrowDir); err != nil {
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
