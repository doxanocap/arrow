package install

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
)

const ManageHelp = `Manage the installed Arrow:
  arrow update [--yes]            set up and update (release files: ARROW_SOURCE)
  arrow version [--json]          version, server, clients, reason for a failure
  arrow reset [--yes] [--all]     reset; the owner only
  arrow engine start|stop|restart|logs|status
  arrow master [--yes]            open the master session (arrow-claude) in this terminal
  arrow engine serve              run the server in this process (how launchd starts it)

State folder: ~/.arrow; ARROW_HOME overrides it.
`

// RunManage handles the commands for the installed product. It returns false
// for anything else, so the caller can continue with the other commands.
func RunManage(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "update":
		return true, runUpdate(ctx, args[1:], in, out, diag)
	case "version":
		return true, runVersion(ctx, args[1:], out, diag)
	case "reset":
		return true, runReset(ctx, args[1:], in, out, diag)
	case "engine":
		return true, runEngine(ctx, args[1:], in, out, diag)
	case "master":
		return true, runMaster(ctx, args[1:], in, out, diag)
	}
	return false, 0
}

// runEngine handles arrow engine ACTION. --yes is read for every action so that
// a bad flag is reported before the action is looked at.
func runEngine(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(out, ManageHelp)
		return 0
	}

	action, rest := args[0], args[1:]
	flags := flag.NewFlagSet("engine "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	yes := flags.Bool("yes", false, "")
	if err := flags.Parse(rest); err != nil || flags.NArg() != 0 {
		return command.EmitFailure(diag, command.UsageFailure("invalid arguments; see arrow engine --help"))
	}

	var err error
	switch action {
	case "serve":
		err = serveEngine(ctx)
	case "status":
		return engineStatus(ctx, out, diag)
	case "logs":
		err = engineLogs(ctx, out, diag)
	case "start", "stop", "restart":
		err = engineControl(ctx, action, *yes, in, out)
	default:
		return command.EmitFailure(diag, command.UsageFailure("unknown engine command; see arrow engine --help"))
	}
	if err != nil {
		return command.EmitFailure(diag, &command.Failure{Kind: "engine_failed", Message: err.Error(), Code: command.ExitFailure})
	}

	return 0
}

// engineStatus prints the job and server state; the exit code is 1 unless the server answers.
func engineStatus(ctx context.Context, out, diag io.Writer) int {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return command.EmitFailure(diag, &command.Failure{Kind: "engine_failed", Message: err.Error(), Code: command.ExitFailure})
	}

	loaded, pid := newLaunchdJob(arrowDir).state(ctx)
	ready := loaded && pid > 0 && serverReady(ctx) == nil
	fmt.Fprintf(out, "loaded=%t pid=%d ready=%t address=%s\n", loaded, pid, ready, home.LocalConnection())
	if !ready {
		return command.ExitFailure
	}

	return 0
}

// engineLogs follows the last lines of the engine log until the context ends.
func engineLogs(ctx context.Context, out, diag io.Writer) error {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, "tail", "-n", "50", "-F", filepath.Join(arrowDir, "logs", "engine.log"))
	cmd.Stdout, cmd.Stderr = out, diag
	if err := cmd.Run(); err != nil {
		return withMessage(err, "log not available: "+oneLineErr(err))
	}

	return nil
}

// engineControl runs start, stop or restart on the installed launchd job.
func engineControl(ctx context.Context, action string, yes bool, in io.Reader, out io.Writer) error {
	arrowDir, err := home.ArrowHome()
	if err != nil {
		return err
	}

	return controlEngine(ctx, newLaunchdJob(arrowDir), action, yes, in, out)
}

// controlEngine starts, stops or restarts the job. A running claude -p turn is
// cut by a stop, so it asks first unless yes is set.
func controlEngine(ctx context.Context, job launchdJob, action string, yes bool, in io.Reader, out io.Writer) error {
	loaded, pid := job.state(ctx)
	running := loaded && pid > 0
	stopping := action == "stop" || action == "restart"

	if stopping && running && ClaudeTurnRunning() && !yes && !confirmRestart(in, out) {
		return errors.New("cancelled: a claude -p turn is running; try later or add --yes")
	}

	if stopping {
		if err := job.stop(ctx); err != nil {
			return err
		}
	}
	if action == "stop" {
		fmt.Fprintln(out, "Server stopped.")
		return nil
	}

	if action == "start" && running {
		fmt.Fprintln(out, "Server is already running.")
		return nil
	}

	if _, err := os.Stat(job.plist); err != nil {
		return errors.New("the job is not set up: run arrow update")
	}
	if err := job.start(ctx); err != nil {
		return err
	}
	if err := waitReady(ctx, readyTimeout); err != nil {
		return withMessage(err, "the server did not respond: "+oneLineErr(err)+". See arrow engine logs")
	}

	fmt.Fprintln(out, "Server is running and ready.")

	return nil
}
