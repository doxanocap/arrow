package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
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
	r.Version, r.Commit, r.Built = clientVersion, clientCommit, clientBuilt
	r.Binary, _ = os.Executable()
	r.Clients = map[string]clientReport{}
	r.Server.Address = localConnection()

	home, err := arrowHome()
	if err != nil {
		r.Problem, r.Fix = err.Error(), "задайте абсолютный ARROW_HOME"
		return r
	}
	r.Server.Home = home
	values, cfgErr := readConfig()
	r.Telegram = values["TELEGRAM_TOKEN"] != ""
	for _, t := range skillTargets() {
		r.Clients[t.client] = clientReport{Path: values[map[string]string{"claude": "CLAUDE_BINARY", "codex": "CODEX_BINARY"}[t.client]], Skill: t.state()}
	}

	loaded, pid := newLaunchdJob(home).state(ctx)
	r.Server.Running = loaded && pid > 0
	if r.Server.Running {
		r.Server.Ready = serverReady(ctx) == nil
	}
	switch {
	case cfgErr != nil:
		r.Problem, r.Fix = "Arrow не настроен: config.env не найден.", "arrow update"
	case !r.Server.Running:
		r.Problem, r.Fix = "Сервер не запущен.", "arrow engine start, а если не помогло, arrow update"
	case !r.Server.Ready:
		r.Problem, r.Fix = "Сервер запущен, но не отвечает.", "arrow engine logs"
	default:
		for name, c := range r.Clients {
			if c.Skill == "stale" || c.Skill == "absent" {
				r.Problem, r.Fix = "Скилл arrow для "+name+" устарел или не записан.", "arrow update"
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
		return emitFailure(diag, usageFailure("version принимает только --json"))
	}
	r := collectVersion(ctx)
	code := 0
	if !r.Server.Ready {
		code = exitFailure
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
	fmt.Fprintf(out, "\nБинарник: %s\n", r.Binary)
	state := "не запущен"
	switch {
	case r.Server.Ready:
		state = "работает, API отвечает"
	case r.Server.Running:
		state = "запущен, API не отвечает"
	}
	fmt.Fprintf(out, "Сервер:   %s, %s\nПапка:    %s\n", state, r.Server.Address, r.Server.Home)
	for _, name := range []string{"claude", "codex"} {
		c := r.Clients[name]
		path := c.Path
		if path == "" {
			path = "не найден"
		}
		fmt.Fprintf(out, "%-9s %s, скилл: %s\n", name+":", path, c.Skill)
	}
	telegram := "выключен"
	if r.Telegram {
		telegram = "включён"
	}
	fmt.Fprintf(out, "Telegram: %s\n", telegram)
	if r.Problem != "" {
		fmt.Fprintf(out, "\n%s Что сделать: %s.\n", r.Problem, r.Fix)
	}
	return code
}
