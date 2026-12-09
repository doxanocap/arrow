package cli

import (
	"github.com/doxanocap/arrow/server/internal/domain/cli/install"
)

const helpText = `Arrow - tasks between agents.

  arrow
      The Arrow window in the terminal: tabs Home, Requests, Agents and Settings.
      ←→ switch tabs, Enter runs the action shown at the bottom, h opens help.

` + install.ManageHelp + `

Agent commands: arrow cli COMMAND [flags]
List of commands: arrow cli --help
`
