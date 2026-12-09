package install

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
)

type clientReport struct {
	Path  string `json:"path"`
	Skill string `json:"skill"`
}

type versionReport struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Built   string `json:"built,omitempty"`
	Binary  string `json:"binary"`
	Server  struct {
		Running bool   `json:"running"`
		Address string `json:"address"`
		Ready   bool   `json:"ready"`
		Home    string `json:"home"`
	} `json:"server"`
	Clients  map[string]clientReport `json:"clients"`
	Telegram bool                    `json:"telegram"`
	Problem  string                  `json:"problem,omitempty"`
	Fix      string                  `json:"fix,omitempty"`
}

// collectVersion reads state only: it never starts, stops or writes anything.
func collectVersion(ctx context.Context) versionReport {
	var r versionReport
	r.Version, r.Commit, r.Built = home.ClientVersion, home.ClientCommit, home.ClientBuilt
	r.Binary, _ = os.Executable()
	r.Clients = map[string]clientReport{}
	r.Server.Address = home.LocalConnection()

	arrowDir, err := home.ArrowHome()
	if err != nil {
		r.Problem, r.Fix = err.Error(), "set ARROW_HOME to an absolute path"
		return r
	}
	r.Server.Home = arrowDir
	values, cfgErr := home.ReadConfig()
	r.Telegram = values["TELEGRAM_TOKEN"] != ""
	for _, t := range skillTargets() {
		r.Clients[t.client] = clientReport{Path: values[map[string]string{"claude": "CLAUDE_BINARY", "codex": "CODEX_BINARY"}[t.client]], Skill: t.state()}
	}

	loaded, pid := newLaunchdJob(arrowDir).state(ctx)
	r.Server.Running = loaded && pid > 0
	if r.Server.Running {
		r.Server.Ready = serverReady(ctx) == nil
	}
	switch {
	case cfgErr != nil:
		r.Problem, r.Fix = "Arrow is not set up: config.env not found.", "arrow update"
	case !r.Server.Running:
		r.Problem, r.Fix = "The server is not running.", "arrow engine start, or arrow update if that does not help"
	case !r.Server.Ready:
		r.Problem, r.Fix = "The server is running but does not respond.", "arrow engine logs"
	default:
		for name, c := range r.Clients {
			if c.Skill == "stale" || c.Skill == "absent" {
				r.Problem, r.Fix = "The arrow skill for "+name+" is outdated or missing.", "arrow update"
				break
			}
		}
	}
	return r
}

// runVersion prints the report; the exit code is not zero when the server is not ready.
func runVersion(ctx context.Context, args []string, out, diag io.Writer) int {
	f := flag.NewFlagSet("version", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	asJSON := f.Bool("json", false, "")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return command.EmitFailure(diag, command.UsageFailure("version accepts only --json"))
	}
	r := collectVersion(ctx)
	code := 0
	if !r.Server.Ready {
		code = command.ExitFailure
	}
	if *asJSON {
		data, _ := json.MarshalIndent(r, "", "  ")
		fmt.Fprintf(out, "%s\n", data)
		return code
	}
	fmt.Fprintf(out, "Arrow %s", r.Version)
	if r.Commit != "" {
		fmt.Fprintf(out, " (%s", r.Commit)
		if r.Built != "" {
			fmt.Fprintf(out, ", %s", r.Built)
		}
		fmt.Fprint(out, ")")
	}
	fmt.Fprintf(out, "\nBinary:   %s\n", r.Binary)
	state := "not running"
	switch {
	case r.Server.Ready:
		state = "running, API ready"
	case r.Server.Running:
		state = "running, API not responding"
	}
	fmt.Fprintf(out, "Server:   %s, %s\nHome:     %s\n", state, r.Server.Address, r.Server.Home)
	for _, name := range []string{"claude", "codex"} {
		c := r.Clients[name]
		path := c.Path
		if path == "" {
			path = "not found"
		}
		fmt.Fprintf(out, "%-9s %s, skill: %s\n", name+":", path, c.Skill)
	}
	telegram := "off"
	if r.Telegram {
		telegram = "on"
	}
	fmt.Fprintf(out, "Telegram: %s\n", telegram)
	if r.Problem != "" {
		fmt.Fprintf(out, "\n%s Fix: %s.\n", r.Problem, r.Fix)
	}
	return code
}
