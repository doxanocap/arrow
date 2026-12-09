package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

const (
	exitFailure    = 1
	exitUsage      = 2
	exitIncomplete = 3
	exitUnknown    = 4
)

type failure struct {
	Kind           string `json:"error"`
	Message        string `json:"message"`
	StatusCode     int    `json:"status_code,omitempty"`
	RequestID      string `json:"request_id,omitempty"`
	PublicError    string `json:"public_error,omitempty"`
	OutcomeUnknown bool   `json:"outcome_unknown,omitempty"`
	code           int
}

func (f *failure) Error() string {
	return f.Message
}

func usageFailure(message string) *failure {
	return &failure{
		Kind:    "usage_error",
		Message: message,
		code:    exitUsage,
	}
}

// Run keeps API JSON on stdout and machine-readable diagnostics on stderr.
// It neither retries a request nor performs implicit ACK or pagination.
func Run(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	if handled, code := runManage(ctx, args, input, output, diagnostic); handled {
		return code
	}
	cliGroup := len(args) > 0 && args[0] == "cli"
	if cliGroup {
		args = args[1:]
	} else if len(args) > 0 && args[0] != "help" && args[0] != "--help" && args[0] != "-h" {
		return emitFailure(diagnostic, usageFailure("use arrow cli for API commands; see arrow --help"))
	}
	// Bare arrow opens the window for a person; piped calls and arrow cli keep help.
	if !cliGroup && len(args) == 0 {
		in, interactive := isTerminal(input)
		_, visible := isTerminal(output)
		if interactive && visible {
			if err := runWorkspace(ctx, in, output); err != nil {
				return emitFailure(diagnostic, &failure{Kind: "terminal_error", Message: err.Error(), code: exitFailure})
			}
			return 0
		}
	}
	cmd, err := parseCommand(args, input)
	if errors.Is(err, flag.ErrHelp) {
		help := helpText
		if cliGroup {
			help = cliHelp
		}
		if _, err := io.WriteString(output, help); err != nil {
			return emitFailure(diagnostic, &failure{
				Kind:    "output_error",
				Message: "cannot write help",
				code:    exitFailure,
			})
		}
		return 0
	}
	if err != nil {
		var problem *failure
		if errors.As(err, &problem) {
			return emitFailure(diagnostic, problem)
		}
		return emitFailure(diagnostic, usageFailure("invalid command arguments"))
	}

	// Install signal cancellation after reading local input. Before a request
	// exists, the default SIGINT behavior can interrupt a blocked stdin read.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cmd.name == "register" {
		result, cfg, err := registerInteractive(ctx, input, diagnostic, cmd.register, cmd.descriptionSet)
		if err != nil {
			var problem *failure
			if errors.As(err, &problem) {
				return emitFailure(diagnostic, problem)
			}
			return emitFailure(diagnostic, &failure{Kind: "registration_error", Message: err.Error(), code: exitFailure})
		}
		if err := writeResult(output, cfg.Output, cmd, result.Body); err != nil {
			return emitFailure(diagnostic, outputFailure(result, true))
		}
		return 0
	}

	cfg, err := readWorkspace()
	if err != nil {
		return emitFailure(diagnostic, usageFailure("cannot read .arrow/config.yaml"))
	}
	cmd.options.Output = cfg.Output

	timeout, err := time.ParseDuration(cmd.options.Timeout)
	if err != nil || timeout <= 0 {
		return emitFailure(diagnostic, usageFailure("invalid internal HTTP timeout"))
	}
	client, err := engine.New(localConnection(), timeout)
	if err != nil {
		return emitFailure(diagnostic, clientFailure(err, false, cmd.name))
	}
	defer client.Close()
	switch cmd.name {
	case "send", "take", "ack", "history", "inbox":
		session, problem := currentSession()
		if problem != nil {
			return emitFailure(diagnostic, problem)
		}
		sessionKey, problem := session.header()
		if problem != nil {
			return emitFailure(diagnostic, problem)
		}
		client.SetIdentity(sessionKey, clientVersion)
	default:
		client.SetIdentity("", clientVersion)
	}

	result, err := execute(ctx, client, cmd)
	mutation := cmd.name == "send" || cmd.name == "ack" || cmd.name == "take"
	if err != nil {
		return emitFailure(diagnostic, clientFailure(err, mutation, cmd.name))
	}

	var sendProblem *failure
	if cmd.name == "send" {
		sendProblem = classifySend(result, cmd.send.To, cmd.send.ReplyTo != "")
	}
	if cmd.options.Output == outputText && (cmd.name == "inbox" || cmd.name == "history" || cmd.name == "timeouts") {
		terminalIn, inputIsTerminal := isTerminal(input)
		_, outputIsTerminal := isTerminal(output)
		if inputIsTerminal && outputIsTerminal {
			if err := viewList(ctx, terminalIn, output, client, cmd, result.Body); err != nil {
				return emitFailure(diagnostic, outputFailure(result, false))
			}
			return 0
		}
	}

	if err := writeResult(output, cmd.options.Output, cmd, result.Body); err != nil {
		return emitFailure(diagnostic, outputFailure(result, mutation))
	}
	if sendProblem != nil {
		return emitFailure(diagnostic, sendProblem)
	}

	return 0
}

type sessionIdentity struct {
	harness string
	id      string
}

func currentSession() (sessionIdentity, *failure) {
	codex := os.Getenv("CODEX_THREAD_ID")
	claude := os.Getenv("CLAUDE_CODE_SESSION_ID")
	if codex != "" && claude != "" {
		return sessionIdentity{}, usageFailure("Two sessions found: set only CODEX_THREAD_ID or CLAUDE_CODE_SESSION_ID")
	}
	if claude != "" {
		return sessionIdentity{harness: "claude", id: claude}, nil
	}
	return sessionIdentity{harness: "codex", id: codex}, nil
}

func (s sessionIdentity) header() (string, *failure) {
	sessionID := s.id
	if sessionID == "" {
		return "", &failure{Kind: "missing_session", Message: "Set CODEX_THREAD_ID or CLAUDE_CODE_SESSION_ID of the current session", code: exitUsage}
	}
	invalidControl := strings.IndexFunc(sessionID, func(r rune) bool {
		return (r < 0x20 && r != '\t') || r == 0x7f
	}) >= 0
	if strings.TrimSpace(sessionID) != sessionID || invalidControl {
		return "", &failure{Kind: "invalid_session", Message: "The ID cannot be sent in the session header", code: exitUsage}
	}
	return s.harness + "=" + sessionID, nil
}

func execute(ctx context.Context, client *engine.Client, cmd command) (engine.Result, error) {
	switch cmd.name {
	case "agents":
		return client.Agents(ctx)
	case "send":
		return client.Send(ctx, cmd.send)
	case "inbox":
		return client.Inbox(ctx, cmd.page)
	case "history":
		return client.History(ctx, cmd.id, cmd.page)
	case "ack":
		return client.Ack(ctx, cmd.id)
	case "take":
		return client.Take(ctx, cmd.id)
	case "timeouts":
		return client.Timeouts(ctx, cmd.page)
	default:
		return engine.Result{}, usageFailure("unknown command")
	}
}

func clientFailure(err error, mutation bool, operation string) *failure {
	problem := &failure{
		Kind:    "request_error",
		Message: "engine request failed",
		code:    exitFailure,
	}
	var clientError *engine.Error
	if !errors.As(err, &clientError) {
		return problem
	}

	problem.Kind = clientError.Kind
	problem.Message = clientError.Message
	problem.StatusCode = clientError.StatusCode
	problem.RequestID = clientError.RequestID
	problem.PublicError = clientError.PublicError
	if clientError.Kind == "http_error" && (operation == "send" || operation == "inbox" || operation == "history" || operation == "take" || operation == "ack") {
		switch clientError.StatusCode {
		case http.StatusBadRequest:
			problem.Kind = "invalid_request_or_session"
			problem.Message = "The server rejected the request: check the session and the command parameters"
		case http.StatusNotFound:
			problem.Kind = "session_or_resource_not_found"
			problem.Message = "The session is not registered, or the message or recipient was not found; check the registration and parameters"
		}
	}
	if clientError.Kind == "config_error" || clientError.Kind == "input_error" {
		problem.code = exitUsage
	}

	definiteRejection := clientError.Kind == "http_error" &&
		clientError.StatusCode >= 400 && clientError.StatusCode < 500 && clientError.StatusCode != http.StatusRequestTimeout
	if mutation && clientError.Dispatched && !definiteRejection {
		problem.code = exitUnknown
		problem.OutcomeUnknown = true
		problem.Message += "; inspect engine state before repeating the operation"
		if operation == "send" {
			problem.Message = clientError.Message + "; check history before resending"
		}
	}

	return problem
}

func outputFailure(result engine.Result, mutation bool) *failure {
	problem := &failure{
		Kind:       "output_error",
		Message:    "cannot write the engine response to stdout",
		StatusCode: result.StatusCode,
		RequestID:  result.RequestID,
		code:       exitFailure,
	}
	if mutation {
		problem.code = exitUnknown
		problem.OutcomeUnknown = true
		problem.Message += "; inspect engine state before repeating the operation"
	}

	return problem
}

func classifySend(result engine.Result, recipients []string, reply bool) *failure {
	unknown := &failure{
		Kind:           "send_unknown",
		Message:        "one or more send outcomes are unknown; check history before resending",
		StatusCode:     result.StatusCode,
		RequestID:      result.RequestID,
		OutcomeUnknown: true,
		code:           exitUnknown,
	}
	var body engine.SendResult
	expected := len(recipients)
	if reply {
		expected = 1
	}
	if json.Unmarshal(result.Body, &body) != nil || len(body.Results) != expected {
		return unknown
	}
	incomplete := false
	for i, item := range body.Results {
		if !reply && (item.To == "" || item.To != recipients[i]) {
			return unknown
		}
		switch item.Error {
		case "":
			if item.ID == "" || item.To == "" {
				return unknown
			}
		case types.RecipientNotFound, types.RecipientDeliveryRejected:
			if item.ID != "" {
				return unknown
			}
			incomplete = true
		case types.RecipientReplyNotFound, types.RecipientReplyConflict:
			if !reply || item.ID != "" {
				return unknown
			}
			incomplete = true
		default:
			return unknown
		}
	}

	if incomplete {
		return &failure{
			Kind:       "send_incomplete",
			Message:    "send was incomplete; inspect each recipient result",
			StatusCode: result.StatusCode,
			RequestID:  result.RequestID,
			code:       exitIncomplete,
		}
	}

	return nil
}

func emitFailure(output io.Writer, problem *failure) int {
	if err := json.NewEncoder(output).Encode(problem); err != nil {
		if problem.OutcomeUnknown {
			return exitUnknown
		}
		return exitFailure
	}

	return problem.code
}
