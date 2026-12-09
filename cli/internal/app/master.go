package app

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

const masterKey = "arrow-claude"

// masterAgent is the part of the owner's agent record that arrow master needs.
type masterAgent struct {
	Key       string  `json:"agent_key"`
	Harness   string  `json:"harness"`
	SessionID *string `json:"session_id"`
	CWD       *string `json:"cwd"`
}

// liveClaude is one running Claude process of a session, from Claude's registry.
type liveClaude struct {
	PID         int    `json:"pid"`
	SessionID   string `json:"sessionId"`
	Kind        string `json:"kind"`
	Interactive bool   `json:"-"`
}

// projectDirName is how Claude names the folder of a working directory.
func projectDirName(cwd string) string {
	return strings.NewReplacer("/", "-", ".", "-").Replace(cwd)
}

func hasTranscript(claudeDir, cwd, id string) bool {
	_, err := os.Stat(filepath.Join(claudeDir, "projects", projectDirName(cwd), id+".jsonl"))
	return err == nil
}

// liveProcesses returns the running processes of a session.
func liveProcesses(claudeDir, id string) []liveClaude {
	files, _ := filepath.Glob(filepath.Join(claudeDir, "sessions", "*.json"))
	var found []liveClaude
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var entry liveClaude
		if json.Unmarshal(data, &entry) != nil || entry.SessionID != id || entry.PID <= 0 {
			continue
		}
		if syscall.Kill(entry.PID, 0) != nil {
			continue // a crashed process leaves its entry behind
		}
		entry.Interactive = entry.Kind == "interactive"
		found = append(found, entry)
	}
	return found
}

func newSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func processTTY(ctx context.Context, pid int) string {
	out, err := exec.CommandContext(ctx, "ps", "-o", "tty=", "-p", fmt.Sprint(pid)).Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "no terminal"
	}
	return strings.TrimSpace(string(out))
}

// stopProcess sends SIGTERM and waits for the process to exit.
func stopProcess(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}
	for range 50 {
		if syscall.Kill(pid, 0) != nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("process %d did not exit within 5 seconds", pid)
}

func runMaster(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) int {
	f := flag.NewFlagSet("master", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	yes := f.Bool("yes", false, "")
	codex := f.Bool("codex", false, "")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return emitFailure(diag, usageFailure("invalid arguments; see arrow --help"))
	}
	fail := func(err error) int {
		return emitFailure(diag, &failure{Kind: "master_failed", Message: err.Error(), code: exitFailure})
	}
	if *codex {
		return fail(errors.New("arrow master --codex is not available yet; open the Codex master from its own folder"))
	}
	if _, ok := isTerminal(os.Stdin); !ok {
		return fail(errors.New("arrow master opens a session and needs a terminal"))
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		return fail(errors.New("claude is not installed or not in PATH"))
	}
	home, err := arrowHome()
	if err != nil {
		return fail(err)
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return fail(err)
	}
	claudeDir := filepath.Join(user, ".claude")

	key := masterKey
	if values, err := readConfig(); err == nil && values["TELEGRAM_MASTER"] != "" {
		key = values["TELEGRAM_MASTER"]
	}
	if key != masterKey {
		return fail(fmt.Errorf("the master is %s; arrow master opens only %s", key, masterKey))
	}

	client, err := engine.New(localConnection(), 10*time.Second)
	if err != nil {
		return fail(err)
	}
	defer client.Close()
	if header, problem := (sessionIdentity{harness: ownerHarness, id: ownerToken()}).header(); problem == nil {
		client.SetIdentity(header, clientVersion)
	}
	result, err := client.OwnerAgents(ctx)
	if err != nil {
		return fail(fmt.Errorf("cannot read the agents (is the server running? try arrow version): %w", err))
	}
	var agents []masterAgent
	if err := json.Unmarshal(result.Body, &agents); err != nil {
		return fail(err)
	}
	var agent *masterAgent
	for i := range agents {
		if agents[i].Key == key {
			agent = &agents[i]
		}
	}
	if agent == nil {
		return fail(fmt.Errorf("agent %s is not registered", key))
	}

	cwd := home
	if agent.CWD != nil && *agent.CWD != "" {
		cwd = *agent.CWD
	}

	id, prompt, fresh := "", "", false
	if agent.SessionID != nil && hasTranscript(claudeDir, cwd, *agent.SessionID) {
		id = *agent.SessionID
		if code := freeSession(ctx, claudeDir, id, *yes, in, out, diag); code != 0 {
			return code
		}
	} else {
		if id, err = newSessionID(); err != nil {
			return fail(err)
		}
		if agent.SessionID == nil {
			fmt.Fprintf(out, "%s has no session yet. Creating one in %s.\n", key, cwd)
		} else {
			fmt.Fprintf(out, "The session of %s is not found under %s. Creating a new one; the old one is left untouched.\n", key, cwd)
		}
		fresh = true
		res, err := client.MasterPrompt(ctx)
		if err != nil {
			return fail(fmt.Errorf("cannot read the master instruction: %w", err))
		}
		var body struct {
			Prompt string `json:"prompt"`
		}
		if json.Unmarshal(res.Body, &body) != nil || body.Prompt == "" {
			return fail(errors.New("the server returned no master instruction"))
		}
		prompt = body.Prompt
		harness := "claude"
		if _, err := client.UpdateAgent(ctx, key, engine.UpdateAgentRequest{Harness: &harness, SessionID: &id}); err != nil {
			return fail(fmt.Errorf("cannot register the new session of %s: %w", key, err))
		}
	}

	if err := os.Chdir(cwd); err != nil {
		return fail(err)
	}
	argv := []string{"claude", "--resume", id}
	if fresh {
		argv = []string{"claude", "--session-id", id, "--name", key}
		if prompt != "" {
			argv = append(argv, "--", prompt)
		}
	}
	// Replace this process: the session belongs to the owner's terminal.
	if err := syscall.Exec(claude, argv, os.Environ()); err != nil {
		return fail(err)
	}
	return 0
}

// freeSession makes sure no other process holds the session. A background turn is
// stopped; a session open in another terminal is closed only after the owner agrees.
func freeSession(ctx context.Context, claudeDir, id string, yes bool, in io.Reader, out, diag io.Writer) int {
	for _, proc := range liveProcesses(claudeDir, id) {
		if proc.Interactive {
			fmt.Fprintf(out, "The master session is open in another terminal: PID %d, %s.\n", proc.PID, processTTY(ctx, proc.PID))
			if !yes {
				fmt.Fprint(out, "Close it and open it here? [y/N]: ")
				line, _ := bufio.NewReader(in).ReadString('\n')
				if answer := strings.ToLower(strings.TrimSpace(line)); answer != "y" && answer != "yes" {
					return emitFailure(diag, &failure{Kind: "master_busy", Message: "left the session open in the other terminal", code: exitFailure})
				}
			}
		} else {
			fmt.Fprintf(out, "Stopping the background turn of the master session (PID %d).\n", proc.PID)
		}
		if err := stopProcess(proc.PID); err != nil {
			return emitFailure(diag, &failure{Kind: "master_failed", Message: err.Error(), code: exitFailure})
		}
	}
	return 0
}
