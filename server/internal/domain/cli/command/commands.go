package command

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
)

type options struct {
	Timeout string
	Output  outputFormat
}

type Command struct {
	Name           string
	Options        options
	ID             string
	Register       engine.RegisterRequest
	DescriptionSet bool
	Page           engine.Page
	Send           engine.SendRequest
}

// ParseCommand reads the global flags, the command name and the command's own
// flags. flag.ErrHelp asks the caller to print help; any other error is a Failure.
func ParseCommand(args []string, input io.Reader) (Command, error) {
	global := flag.NewFlagSet("arrow", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	if err := global.Parse(args); err != nil {
		return Command{}, parseFailure(err)
	}

	args = global.Args()
	if len(args) == 0 || args[0] == "help" {
		return Command{}, flag.ErrHelp
	}

	cmd := Command{
		Name:    args[0],
		Options: options{Timeout: "10m"},
		Page:    engine.Page{Limit: 100},
	}
	rest := args[1:]

	var err error
	switch cmd.Name {
	case "agents":
		err = parseAgents(&cmd, rest)
	case "register":
		err = parseRegister(&cmd, rest)
	case "send":
		err = parseSend(&cmd, rest, input)
	case "inbox", "history", "timeouts":
		err = parsePage(&cmd, rest)
	case "ack", "take":
		err = parseMessageID(&cmd, rest)
	default:
		err = UsageFailure("unknown command; use arrow --help")
	}
	if err != nil {
		return Command{}, err
	}

	return cmd, nil
}

func newFlagSet(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	return flags
}

// parseFlags parses args and returns the positional arguments left over.
func parseFlags(flags *flag.FlagSet, args []string) ([]string, error) {
	if err := flags.Parse(args); err != nil {
		return nil, parseFailure(err)
	}

	return flags.Args(), nil
}

func rejectPositional(positional []string) error {
	if len(positional) != 0 {
		return UsageFailure("unexpected positional arguments; use arrow --help")
	}

	return nil
}

func parseAgents(cmd *Command, args []string) error {
	positional, err := parseFlags(newFlagSet(cmd.Name), args)
	if err != nil {
		return err
	}

	return rejectPositional(positional)
}

func parseRegister(cmd *Command, args []string) error {
	var cwd string
	flags := newFlagSet(cmd.Name)
	flags.StringVar(&cmd.Register.Key, "agent_key", "", "")
	flags.StringVar(&cmd.Register.Role, "role", "", "")
	flags.StringVar(&cmd.Register.SessionID, "session_id", "", "")
	flags.StringVar(&cmd.Register.Harness, "harness", "", "")
	flags.StringVar(&cmd.Register.Description, "description", "", "")
	flags.StringVar(&cwd, "cwd", "", "")

	positional, err := parseFlags(flags, args)
	if err != nil {
		return err
	}
	if err := rejectPositional(positional); err != nil {
		return err
	}

	register := &cmd.Register
	cmd.DescriptionSet = flagWasSet(flags, "description")

	if flagWasSet(flags, "harness") && register.Harness != "codex" && register.Harness != "claude" {
		return UsageFailure("--harness must be codex or claude")
	}
	if flagWasSet(flags, "session_id") && (register.SessionID == "" || strings.TrimSpace(register.SessionID) != register.SessionID) {
		return UsageFailure("--session_id must be nonempty and have no surrounding spaces")
	}
	// Flags given: both the address and the role are needed. No flags: the dialog asks.
	if len(args) > 0 && (strings.TrimSpace(register.Key) == "" || strings.TrimSpace(register.Role) == "") {
		return UsageFailure("register requires both --agent_key and --role")
	}

	if flagWasSet(flags, "cwd") {
		dir, problem := sessionDir(cwd)
		if problem != nil {
			return problem
		}
		register.CWD = &dir
	}

	return nil
}

func parseSend(cmd *Command, args []string, input io.Reader) error {
	var (
		to       recipients
		textFile string
	)
	send := &cmd.Send
	flags := newFlagSet(cmd.Name)
	flags.Var(&to, "to", "")
	flags.BoolVar(&send.Steer, "steer", false, "")
	flags.StringVar(&send.ReplyTo, "reply_to", "", "")
	flags.Int64Var(&send.TimeoutSeconds, "timeout_seconds", 0, "")
	flags.StringVar(&send.ParentUID, "parent_uid", "", "")
	flags.StringVar(&send.Text, "text", "", "")
	flags.StringVar(&textFile, "text-file", "", "")

	positional, err := parseFlags(flags, args)
	if err != nil {
		return err
	}
	if err := rejectPositional(positional); err != nil {
		return err
	}

	timeoutSet := flagWasSet(flags, "timeout_seconds")
	parentSet := flagWasSet(flags, "parent_uid")

	if timeoutSet && send.TimeoutSeconds <= 0 {
		return UsageFailure("--timeout_seconds must be positive")
	}
	if parentSet && strings.TrimSpace(send.ParentUID) == "" {
		return UsageFailure("--parent_uid requires a message UUID")
	}
	if flagWasSet(flags, "reply_to") && strings.TrimSpace(send.ReplyTo) == "" {
		return UsageFailure("--reply_to requires a message UUID")
	}

	switch {
	case send.ReplyTo != "":
		if len(to) != 0 || parentSet || timeoutSet || send.Steer {
			return UsageFailure("--reply_to cannot be combined with --to, --parent_uid, --timeout_seconds or --steer")
		}
	case len(to) == 0:
		return UsageFailure("send requires --to or --reply_to")
	case send.Steer && (len(to) != 1 || timeoutSet):
		return UsageFailure("--steer requires exactly one --to and does not accept --timeout_seconds")
	}

	textSet, fileSet := flagWasSet(flags, "text"), flagWasSet(flags, "text-file")
	if textSet == fileSet || (fileSet && textFile == "") {
		return UsageFailure("send requires exactly one of --text or --text-file; use --text-file - for stdin")
	}
	if fileSet {
		text, err := readText(textFile, input)
		if err != nil {
			return err
		}
		send.Text = text
	}
	if !utf8.ValidString(send.Text) {
		return UsageFailure("message text must be valid UTF-8")
	}

	send.To = []string(to)

	return nil
}

// parsePage reads the paging flags of inbox, history and timeouts; history also
// takes the other agent's address as its one positional argument.
func parsePage(cmd *Command, args []string) error {
	flags := newFlagSet(cmd.Name)
	flags.StringVar(&cmd.Page.After, "after", "", "")
	flags.IntVar(&cmd.Page.Limit, "limit", 100, "")

	positional, err := parseFlags(flags, args)
	if err != nil {
		return err
	}

	if cmd.Name == "history" {
		if len(positional) != 1 || positional[0] == "" {
			return UsageFailure("history requires AGENT_ID")
		}
		cmd.ID = positional[0]
	} else if err := rejectPositional(positional); err != nil {
		return err
	}

	if cmd.Page.Limit < 1 || cmd.Page.Limit > 200 {
		return UsageFailure("--limit must be 1..200")
	}

	return nil
}

func parseMessageID(cmd *Command, args []string) error {
	flags := newFlagSet(cmd.Name)
	flags.StringVar(&cmd.ID, "message_id", "", "")

	positional, err := parseFlags(flags, args)
	if err != nil {
		return err
	}
	if err := rejectPositional(positional); err != nil {
		return err
	}

	if cmd.ID == "" {
		return UsageFailure("--message_id is required")
	}

	return nil
}

func parseFailure(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return flag.ErrHelp
	}

	// flag errors can echo argument values, including accidentally passed secrets.
	return UsageFailure("invalid command arguments; use arrow --help")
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
			return "", UsageFailure("cannot open --text-file")
		}
		opened, input = file, file
	}
	if input == nil {
		return "", UsageFailure("stdin is unavailable")
	}

	raw, readErr := io.ReadAll(io.LimitReader(input, engine.MaxRequestBody+1))
	var closeErr error
	if opened != nil {
		closeErr = opened.Close()
	}
	if readErr != nil || closeErr != nil {
		return "", UsageFailure("cannot read --text-file or stdin")
	}
	if len(raw) > engine.MaxRequestBody {
		return "", UsageFailure("text input exceeds 64 KiB")
	}

	return string(raw), nil
}
