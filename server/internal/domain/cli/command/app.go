package command

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine/wire"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

const (
	ExitFailure    = 1
	exitUsage      = 2
	exitIncomplete = 3
	exitUnknown    = 4
)

// OwnerHarness marks the installation owner, who acts from the window as user.
const OwnerHarness = "owner"

type Failure struct {
	Kind           string `json:"error"`
	Message        string `json:"message"`
	StatusCode     int    `json:"status_code,omitempty"`
	RequestID      string `json:"request_id,omitempty"`
	PublicError    string `json:"public_error,omitempty"`
	OutcomeUnknown bool   `json:"outcome_unknown,omitempty"`
	Code           int    `json:"-"`
}

func (f *Failure) Error() string {
	return f.Message
}

func UsageFailure(message string) *Failure {
	return &Failure{
		Kind:    "usage_error",
		Message: message,
		Code:    exitUsage,
	}
}

// sessionCommands carry the caller's session in X-Session-Key; mutations change
// state, so a failed one may have been applied.
var (
	sessionCommands  = []string{"send", "take", "ack", "history", "inbox"}
	mutationCommands = []string{"send", "ack", "take"}
	listCommands     = []string{"inbox", "history", "timeouts"}
)

// Run keeps API JSON on stdout and machine-readable diagnostics on stderr.
// It neither retries a request nor performs implicit ACK or pagination. help is
// the text printed for --help.
func Run(ctx context.Context, args []string, help string, input io.Reader, output, diagnostic io.Writer) int {
	cmd, err := ParseCommand(args, input)
	if errors.Is(err, flag.ErrHelp) {
		return printHelp(help, output, diagnostic)
	}
	if err != nil {
		return EmitFailure(diagnostic, failureFrom(err, UsageFailure("invalid command arguments")))
	}

	// Install signal cancellation after reading local input. Before a request
	// exists, the default SIGINT behavior can interrupt a blocked stdin read.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cmd.Name == "register" {
		return runRegister(ctx, cmd, input, output, diagnostic)
	}

	return runRequest(ctx, cmd, input, output, diagnostic)
}

func printHelp(help string, output, diagnostic io.Writer) int {
	if _, err := io.WriteString(output, help); err != nil {
		return EmitFailure(diagnostic, &Failure{
			Kind:    "output_error",
			Message: "cannot write help",
			Code:    ExitFailure,
		})
	}

	return 0
}

// failureFrom returns err when it already is a Failure, otherwise fallback.
func failureFrom(err error, fallback *Failure) *Failure {
	var problem *Failure
	if errors.As(err, &problem) {
		return problem
	}

	return fallback
}

func runRegister(ctx context.Context, cmd Command, input io.Reader, output, diagnostic io.Writer) int {
	result, cfg, err := registerInteractive(ctx, input, diagnostic, cmd.Register, cmd.DescriptionSet)
	if err != nil {
		fallback := &Failure{Kind: "registration_error", Message: err.Error(), Code: ExitFailure}
		return EmitFailure(diagnostic, failureFrom(err, fallback))
	}

	if err := writeResult(output, cfg.Output, cmd, result.Body); err != nil {
		return EmitFailure(diagnostic, outputFailure(result, true))
	}

	return 0
}

// runRequest sends one API command and prints its result.
func runRequest(ctx context.Context, cmd Command, input io.Reader, output, diagnostic io.Writer) int {
	cfg, err := readWorkspace()
	if err != nil {
		return EmitFailure(diagnostic, UsageFailure("cannot read .arrow/config.yaml"))
	}
	cmd.Options.Output = cfg.Output

	client, problem := newClient(cmd)
	if problem != nil {
		return EmitFailure(diagnostic, problem)
	}
	defer client.Close()

	result, err := Execute(ctx, client, cmd)
	mutation := slices.Contains(mutationCommands, cmd.Name)
	if err != nil {
		return EmitFailure(diagnostic, ClientFailure(err, mutation, cmd.Name))
	}

	var sendProblem *Failure
	if cmd.Name == "send" {
		sendProblem = ClassifySend(result, cmd.Send.To, cmd.Send.ReplyTo != "")
	}

	if cmd.Options.Output == outputText && slices.Contains(listCommands, cmd.Name) {
		if terminalIn, ok := terminal.Interactive(input, output); ok {
			if err := viewList(ctx, terminalIn, output, client, cmd, result.Body); err != nil {
				return EmitFailure(diagnostic, outputFailure(result, false))
			}
			return 0
		}
	}

	if err := writeResult(output, cmd.Options.Output, cmd, result.Body); err != nil {
		return EmitFailure(diagnostic, outputFailure(result, mutation))
	}
	if sendProblem != nil {
		return EmitFailure(diagnostic, sendProblem)
	}

	return 0
}

// newClient connects to the engine and, for commands that act as a session,
// attaches the caller's identity.
func newClient(cmd Command) (*engine.Client, *Failure) {
	timeout, err := time.ParseDuration(cmd.Options.Timeout)
	if err != nil || timeout <= 0 {
		return nil, UsageFailure("invalid internal HTTP timeout")
	}

	client, err := engine.New(home.LocalConnection(), timeout)
	if err != nil {
		return nil, ClientFailure(err, false, cmd.Name)
	}

	if !slices.Contains(sessionCommands, cmd.Name) {
		client.SetIdentity("", home.ClientVersion)
		return client, nil
	}

	session, problem := CurrentSession()
	if problem != nil {
		client.Close()
		return nil, problem
	}
	sessionKey, problem := session.Header()
	if problem != nil {
		client.Close()
		return nil, problem
	}
	client.SetIdentity(sessionKey, home.ClientVersion)

	return client, nil
}

type SessionIdentity struct {
	Harness string
	ID      string
}

func CurrentSession() (SessionIdentity, *Failure) {
	codex := os.Getenv("CODEX_THREAD_ID")
	claude := os.Getenv("CLAUDE_CODE_SESSION_ID")
	if codex != "" && claude != "" {
		return SessionIdentity{}, UsageFailure("Two sessions found: set only CODEX_THREAD_ID or CLAUDE_CODE_SESSION_ID")
	}
	if claude != "" {
		return SessionIdentity{Harness: "claude", ID: claude}, nil
	}
	return SessionIdentity{Harness: "codex", ID: codex}, nil
}

func (s SessionIdentity) Header() (string, *Failure) {
	sessionID := s.ID
	if sessionID == "" {
		return "", &Failure{Kind: "missing_session", Message: "Set CODEX_THREAD_ID or CLAUDE_CODE_SESSION_ID of the current session", Code: exitUsage}
	}
	invalidControl := strings.IndexFunc(sessionID, func(r rune) bool {
		return (r < 0x20 && r != '\t') || r == 0x7f
	}) >= 0
	if strings.TrimSpace(sessionID) != sessionID || invalidControl {
		return "", &Failure{Kind: "invalid_session", Message: "The ID cannot be sent in the session header", Code: exitUsage}
	}
	return s.Harness + "=" + sessionID, nil
}

func Execute(ctx context.Context, client *engine.Client, cmd Command) (engine.Result, error) {
	switch cmd.Name {
	case "agents":
		return client.Agents(ctx)
	case "send":
		return client.Send(ctx, cmd.Send)
	case "inbox":
		return client.Inbox(ctx, cmd.Page)
	case "history":
		return client.History(ctx, cmd.ID, cmd.Page)
	case "ack":
		return client.Ack(ctx, cmd.ID)
	case "take":
		return client.Take(ctx, cmd.ID)
	case "timeouts":
		return client.Timeouts(ctx, cmd.Page)
	default:
		return engine.Result{}, UsageFailure("unknown command")
	}
}

func ClientFailure(err error, mutation bool, operation string) *Failure {
	problem := &Failure{
		Kind:    "request_error",
		Message: "engine request failed",
		Code:    ExitFailure,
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
	if clientError.Kind == "http_error" && slices.Contains(sessionCommands, operation) {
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
		problem.Code = exitUsage
	}

	definiteRejection := clientError.Kind == "http_error" &&
		clientError.StatusCode >= 400 && clientError.StatusCode < 500 && clientError.StatusCode != http.StatusRequestTimeout
	if mutation && clientError.Dispatched && !definiteRejection {
		problem.Code = exitUnknown
		problem.OutcomeUnknown = true
		problem.Message += "; inspect engine state before repeating the operation"
		if operation == "send" {
			problem.Message = clientError.Message + "; check history before resending"
		}
	}

	return problem
}

func outputFailure(result engine.Result, mutation bool) *Failure {
	problem := &Failure{
		Kind:       "output_error",
		Message:    "cannot write the engine response to stdout",
		StatusCode: result.StatusCode,
		RequestID:  result.RequestID,
		Code:       ExitFailure,
	}
	if mutation {
		problem.Code = exitUnknown
		problem.OutcomeUnknown = true
		problem.Message += "; inspect engine state before repeating the operation"
	}

	return problem
}

func ClassifySend(result engine.Result, recipients []string, reply bool) *Failure {
	unknown := &Failure{
		Kind:           "send_unknown",
		Message:        "one or more send outcomes are unknown; check history before resending",
		StatusCode:     result.StatusCode,
		RequestID:      result.RequestID,
		OutcomeUnknown: true,
		Code:           exitUnknown,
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
		case wire.RecipientNotFound, wire.RecipientDeliveryRejected:
			if item.ID != "" {
				return unknown
			}
			incomplete = true
		case wire.RecipientReplyNotFound, wire.RecipientReplyConflict:
			if !reply || item.ID != "" {
				return unknown
			}
			incomplete = true
		default:
			return unknown
		}
	}

	if incomplete {
		return &Failure{
			Kind:       "send_incomplete",
			Message:    "send was incomplete; inspect each recipient result",
			StatusCode: result.StatusCode,
			RequestID:  result.RequestID,
			Code:       exitIncomplete,
		}
	}

	return nil
}

func EmitFailure(output io.Writer, problem *Failure) int {
	if err := json.NewEncoder(output).Encode(problem); err != nil {
		if problem.OutcomeUnknown {
			return exitUnknown
		}
		return ExitFailure
	}

	return problem.Code
}
