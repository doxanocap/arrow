package install

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// launchdJob is the one launchd job that runs "arrow engine serve" for an
// Arrow home. Its label depends on the home path, so two homes never collide.
type launchdJob struct {
	arrowDir string
	label    string
	plist    string
}

func newLaunchdJob(arrowDir string) launchdJob {
	sum := sha256.Sum256([]byte(arrowDir))
	return launchdJob{
		arrowDir: arrowDir,
		label:    "local.arrow." + hex.EncodeToString(sum[:8]) + ".engine",
		plist:    filepath.Join(arrowDir, "launchd", "engine.plist"),
	}
}

func (j launchdJob) target() string { return fmt.Sprintf("gui/%d/%s", os.Getuid(), j.label) }

func launchctl(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "launchctl", args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

var pidPattern = regexp.MustCompile(`(?m)^\s*pid = ([0-9]+)$`)

// state reports whether the job is loaded and its process id (0 when none).
func (j launchdJob) state(ctx context.Context) (loaded bool, pid int) {
	out, err := launchctl(ctx, 5*time.Second, "print", j.target())
	if err != nil {
		return false, 0
	}
	if m := pidPattern.FindStringSubmatch(out); m != nil {
		pid, _ = strconv.Atoi(m[1])
	}
	return true, pid
}

// stop unloads the job and waits until its process has exited.
func (j launchdJob) stop(ctx context.Context) error {
	loaded, pid := j.state(ctx)
	if !loaded {
		return nil
	}
	if out, err := launchctl(ctx, 20*time.Second, "bootout", j.target()); err != nil {
		return fmt.Errorf("launchctl bootout: %s", terminal.OneLine(out))
	}
	deadline := time.Now().Add(20 * time.Second)
	for pid > 0 && processAlive(pid) {
		if time.Now().After(deadline) {
			return errors.New("the server process did not exit")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func (j launchdJob) start(ctx context.Context) error {
	if out, err := launchctl(ctx, 10*time.Second, "bootstrap", fmt.Sprintf("gui/%d", os.Getuid()), j.plist); err != nil {
		return fmt.Errorf("launchctl bootstrap: %s", terminal.OneLine(out))
	}
	return nil
}

func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// writePlist writes the job description. It holds only paths: the server reads
// its secrets from config.env after it starts.
func (j launchdJob) writePlist(binary string, searchPath []string) error {
	logFile := filepath.Join(j.arrowDir, "logs", "engine.log")
	userHome, _ := os.UserHomeDir()
	var b strings.Builder
	esc := func(s string) string {
		var buf bytes.Buffer
		_ = xml.EscapeText(&buf, []byte(s))
		return buf.String()
	}
	str := func(key, value string) { fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", key, esc(value)) }
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	str("Label", j.label)
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, arg := range []string{binary, "engine", "serve"} {
		fmt.Fprintf(&b, "\t\t<string>%s</string>\n", esc(arg))
	}
	b.WriteString("\t</array>\n")
	str("WorkingDirectory", j.arrowDir)
	b.WriteString("\t<key>RunAtLoad</key>\n\t<true/>\n\t<key>KeepAlive</key>\n\t<false/>\n\t<key>ExitTimeOut</key>\n\t<integer>15</integer>\n\t<key>Umask</key>\n\t<integer>63</integer>\n")
	str("ProcessType", "Background")
	str("StandardOutPath", logFile)
	str("StandardErrorPath", logFile)
	b.WriteString("\t<key>EnvironmentVariables</key>\n\t<dict>\n")
	fmt.Fprintf(&b, "\t\t<key>ARROW_HOME</key>\n\t\t<string>%s</string>\n", esc(j.arrowDir))
	fmt.Fprintf(&b, "\t\t<key>HOME</key>\n\t\t<string>%s</string>\n", esc(userHome))
	fmt.Fprintf(&b, "\t\t<key>PATH</key>\n\t\t<string>%s</string>\n", esc(strings.Join(searchPath, ":")))
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")

	if err := os.MkdirAll(filepath.Dir(j.plist), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(j.plist), ".engine-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if out, err := exec.Command("plutil", "-lint", tmp.Name()).CombinedOutput(); err != nil {
		return fmt.Errorf("plist failed validation: %s", terminal.OneLine(string(out)))
	}
	return os.Rename(tmp.Name(), j.plist)
}
