package cli

import (
	"context"
	"io"
	"os"

	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/install"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
	"github.com/doxanocap/arrow/server/internal/domain/cli/tui"
)

// Run dispatches the arrow command line: manage commands, arrow cli, the window.
// It returns the process exit code.
func Run(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	if handled, code := install.RunManage(ctx, args, input, output, diagnostic); handled {
		return code
	}

	if len(args) > 0 && args[0] == "cli" {
		return command.Run(ctx, args[1:], command.CLIHelp, input, output, diagnostic)
	}

	if len(args) > 0 && !isHelp(args[0]) {
		return command.EmitFailure(diagnostic, command.UsageFailure("use arrow cli for API commands; see arrow --help"))
	}

	// Bare arrow opens the window for a person; piped calls keep the help.
	if len(args) == 0 {
		if terminalIn, ok := terminal.Interactive(input, output); ok {
			return runWindow(ctx, terminalIn, output, diagnostic)
		}
	}

	return command.Run(ctx, args, helpText, input, output, diagnostic)
}

// runWindow opens the Arrow window and reports a terminal failure on diagnostic.
func runWindow(ctx context.Context, input *os.File, output, diagnostic io.Writer) int {
	if err := tui.RunWorkspace(ctx, input, output); err != nil {
		return command.EmitFailure(diagnostic, &command.Failure{Kind: "terminal_error", Message: err.Error(), Code: command.ExitFailure})
	}

	return 0
}

func isHelp(arg string) bool {
	return arg == "help" || arg == "--help" || arg == "-h"
}
