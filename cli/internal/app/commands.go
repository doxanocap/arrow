package app

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

type options struct {
	Timeout string
	Output  outputFormat
}

type command struct {
	name           string
	options        options
	id             string
	register       engine.RegisterRequest
	descriptionSet bool
	page           engine.Page
	send           engine.SendRequest
}

func parseCommand(args []string, input io.Reader) (command, error) {
	cfg := options{
		Timeout: "10m",
	}
	global := flag.NewFlagSet("arrow", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	if err := global.Parse(args); err != nil {
		return command{}, parseFailure(err)
	}
	args = global.Args()
	if len(args) == 0 || args[0] == "help" {
		return command{}, flag.ErrHelp
	}

	cmd := command{
		name:    args[0],
		options: cfg,
		page:    engine.Page{Limit: 100},
	}
	flags := flag.NewFlagSet(cmd.name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var to recipients
	var textFile, cwd string
	switch cmd.name {
	case "agents":
	case "register":
		flags.StringVar(&cmd.register.Key, "agent_key", "", "")
		flags.StringVar(&cmd.register.Role, "role", "", "")
		flags.StringVar(&cmd.register.SessionID, "session_id", "", "")
		flags.StringVar(&cmd.register.Harness, "harness", "", "")
		flags.StringVar(&cmd.register.Description, "description", "", "")
		flags.StringVar(&cwd, "cwd", "", "")
	case "send":
		flags.Var(&to, "to", "")
		flags.BoolVar(&cmd.send.Steer, "steer", false, "")
		flags.StringVar(&cmd.send.ReplyTo, "reply_to", "", "")
		flags.Int64Var(&cmd.send.TimeoutSeconds, "timeout_seconds", 0, "")
		flags.StringVar(&cmd.send.ParentUID, "parent_uid", "", "")
		flags.StringVar(&cmd.send.Text, "text", "", "")
		flags.StringVar(&textFile, "text-file", "", "")
	case "inbox", "history", "timeouts":
		flags.StringVar(&cmd.page.After, "after", "", "")
		flags.IntVar(&cmd.page.Limit, "limit", 100, "")
	case "ack", "take":
		flags.StringVar(&cmd.id, "message_id", "", "")
	default:
		return command{}, usageFailure("unknown command; use arrow --help")
	}
	commandArgs := args[1:]
	if err := flags.Parse(commandArgs); err != nil {
		return command{}, parseFailure(err)
	}
	positional := flags.Args()
	if cmd.name == "history" {
		if len(positional) != 1 || positional[0] == "" {
			return command{}, usageFailure("history requires AGENT_ID")
		}
		cmd.id = positional[0]
	} else if len(positional) != 0 {
		return command{}, usageFailure("unexpected positional arguments; use arrow --help")
	}

	switch cmd.name {
	case "register":
		cmd.descriptionSet = flagWasSet(flags, "description")
		if flagWasSet(flags, "harness") && cmd.register.Harness != "codex" && cmd.register.Harness != "claude" {
			return command{}, usageFailure("--harness must be codex or claude")
		}
		if flagWasSet(flags, "session_id") && (cmd.register.SessionID == "" || strings.TrimSpace(cmd.register.SessionID) != cmd.register.SessionID) {
			return command{}, usageFailure("--session_id must be nonempty and have no surrounding spaces")
		}
		if len(commandArgs) > 0 && (strings.TrimSpace(cmd.register.Key) == "" || strings.TrimSpace(cmd.register.Role) == "") {
			return command{}, usageFailure("register requires both --agent_key and --role")
		}
		if flagWasSet(flags, "cwd") {
			dir, problem := sessionDir(cwd)
			if problem != nil {
				return command{}, problem
			}
			cmd.register.CWD = &dir
		}
	case "send":
		if flagWasSet(flags, "timeout_seconds") && cmd.send.TimeoutSeconds <= 0 {
			return command{}, usageFailure("--timeout_seconds must be positive")
		}
		if flagWasSet(flags, "parent_uid") && strings.TrimSpace(cmd.send.ParentUID) == "" {
			return command{}, usageFailure("--parent_uid requires a message UUID")
		}
		if flagWasSet(flags, "reply_to") && strings.TrimSpace(cmd.send.ReplyTo) == "" {
			return command{}, usageFailure("--reply_to requires a message UUID")
		}
		if cmd.send.ReplyTo != "" {
			if len(to) != 0 || flagWasSet(flags, "parent_uid") || flagWasSet(flags, "timeout_seconds") || cmd.send.Steer {
				return command{}, usageFailure("--reply_to cannot be combined with --to, --parent_uid, --timeout_seconds or --steer")
			}
		} else if len(to) == 0 {
			return command{}, usageFailure("send requires --to or --reply_to")
		}
		if cmd.send.ReplyTo == "" && cmd.send.Steer && (len(to) != 1 || flagWasSet(flags, "timeout_seconds")) {
			return command{}, usageFailure("--steer requires exactly one --to and does not accept --timeout_seconds")
		}
		textSet, fileSet := flagWasSet(flags, "text"), flagWasSet(flags, "text-file")
		if textSet == fileSet || (fileSet && textFile == "") {
			return command{}, usageFailure("send requires exactly one of --text or --text-file; use --text-file - for stdin")
		}
		if fileSet {
			text, err := readText(textFile, input)
			if err != nil {
				return command{}, err
			}
			cmd.send.Text = text
		}
		if !utf8.ValidString(cmd.send.Text) {
			return command{}, usageFailure("message text must be valid UTF-8")
		}
		cmd.send.To = []string(to)
	case "inbox", "history", "timeouts":
		if cmd.page.Limit < 1 || cmd.page.Limit > 200 {
			return command{}, usageFailure("--limit must be 1..200")
		}
	}

	if (cmd.name == "take" || cmd.name == "ack") && cmd.id == "" {
		return command{}, usageFailure("--message_id is required")
	}
	return cmd, nil
}

func parseFailure(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return flag.ErrHelp
	}

	// flag errors can echo argument values, including accidentally passed secrets.
	return usageFailure("invalid command arguments; use arrow --help")
}

func flagWasSet(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(value *flag.Flag) {
		if value.Name == name {
			found = true
		}
	})

	return found
}

type recipients []string

func (r *recipients) String() string {
	return strings.Join(*r, ",")
}

func (r *recipients) Set(value string) error {
	*r = append(*r, value)

	return nil
}

func readText(path string, input io.Reader) (string, error) {
	var opened *os.File
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return "", usageFailure("cannot open --text-file")
		}
		opened, input = file, file
	}
	if input == nil {
		return "", usageFailure("stdin is unavailable")
	}

	raw, readErr := io.ReadAll(io.LimitReader(input, engine.MaxRequestBody+1))
	var closeErr error
	if opened != nil {
		closeErr = opened.Close()
	}
	if readErr != nil || closeErr != nil {
		return "", usageFailure("cannot read --text-file or stdin")
	}
	if len(raw) > engine.MaxRequestBody {
		return "", usageFailure("text input exceeds 64 KiB")
	}

	return string(raw), nil
}
