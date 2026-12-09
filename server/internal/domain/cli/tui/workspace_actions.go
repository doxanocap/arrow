package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine/wire"
	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// workspaceForm is drawn over the tab: n is a new request, y a reply, a an agent edit.
type workspaceForm struct {
	kind      rune
	title     string
	fields    []workspaceField
	index     int
	replyTo   string
	replyText string
	entry     engine.Agent
}

type workspaceField struct {
	label     string
	value     string
	multiline bool
}

func (w *workspace) openForm(key rune) {
	w.notice = ""
	switch key {
	case 'a':
		if len(w.agents) == 0 {
			return
		}
		entry := w.agents[clampIndex(w.agentsTab.index, len(w.agents))]
		cwd := ""
		if entry.CWD != nil {
			cwd = *entry.CWD
		}
		fields := []workspaceField{
			{label: labelAddress, value: entry.ID},
			{label: labelRole, value: entry.Role},
			{label: labelDescription, value: entry.Description},
			{label: labelFolder, value: cwd},
		}
		// Built-in agents, the master, user and telegram keep their address.
		if reservedAgentKey(entry.ID) {
			fields = fields[1:]
		}
		w.form = &workspaceForm{kind: key, title: "Edit " + entry.ID, entry: entry, fields: fields}
	case 'y':
		m, _ := w.selectedMessage()
		if !w.canReply(m) {
			w.notice = "You can reply only to your own taken request."
			return
		}
		w.form = &workspaceForm{kind: key, title: "Result for " + agentLabel(messageSender(m)), replyTo: m.ID, replyText: m.Text,
			fields: []workspaceField{{label: "Text", multiline: true}}}
	default:
		if !w.canAct() {
			w.notice = "Only the owner can write: the window did not get the owner session."
			return
		}
		peer := ""
		if w.tab == tabAgents && len(w.agents) > 0 && !isOwnerKey(w.agentsTab.key) {
			peer = w.agentsTab.key
		}
		w.form = &workspaceForm{kind: 'n', title: "New request", fields: []workspaceField{
			{label: "To · comma separated", value: peer},
			{label: "Deadline in seconds · optional"},
			{label: "Text", multiline: true},
		}}
		if peer != "" {
			w.form.index = 2
		}
	}
}

func (w *workspace) isIncoming(m engine.Message) bool {
	return w.canAct() && m.ID != "" && m.To == w.self.ID
}

func (w *workspace) canReply(m engine.Message) bool {
	return w.isIncoming(m) && m.Type == wire.MessageRequest && m.ReceivedAt != nil && m.RespondedAt == nil
}

func (w *workspace) markMessage(ctx context.Context, action string) {
	message, _ := w.selectedMessage()
	success := "Request taken."
	if action == "ack" {
		success = "Receipt of the result acknowledged."
	}
	if !w.isIncoming(message) || (action == "take" && !canTake(message)) || (action == "ack" && !canAck(message)) {
		w.notice = "This action is not available for the selected record."
		return
	}

	_, err := command.Execute(ctx, w.client, command.Command{Name: action, ID: message.ID})
	if err != nil {
		w.notice = workspaceMutationError(err, action)
		return
	}

	w.refresh(ctx)
	w.notice = success
}

func canTake(m engine.Message) bool {
	if !waitingRequest(m) || m.DeliveryState == nil {
		return false
	}
	switch *m.DeliveryState {
	case "queued", "unknown":
		return true
	default:
		return false
	}
}

func waitingRequest(m engine.Message) bool {
	return m.Type == wire.MessageRequest && m.ReceivedAt == nil && m.RespondedAt == nil
}

func canAck(m engine.Message) bool {
	return m.Type == wire.MessageResponse && m.AckAt == nil
}

func (w *workspace) editForm(ctx context.Context, key rune) {
	form := w.form
	field := &form.fields[form.index]
	switch key {
	case 27:
		w.form = nil
	case '\t', '\r':
		form.index = (form.index + 1) % len(form.fields)
	case 19:
		w.submitForm(ctx)
	case '\n':
		if field.multiline {
			field.insert("\n")
		}
	case 21:
		field.value = ""
	case 127, 8:
		_, size := utf8.DecodeLastRuneInString(field.value)
		field.value = field.value[:len(field.value)-size]
	default:
		if unicode.IsPrint(key) {
			field.insert(string(key))
		}
	}
}

func (f *workspaceField) insert(text string) {
	if !f.multiline {
		text = terminal.OneLine(text)
	}
	if len(f.value)+len(text) <= engine.MaxRequestBody {
		f.value += text
	}
}

func (w *workspace) submitForm(ctx context.Context) {
	form := w.form
	if form.kind == 'a' {
		w.saveAgent(ctx, form)
		return
	}

	if !w.canAct() {
		w.notice = "The session is no longer confirmed. Refresh the registry."
		w.form = nil
		return
	}
	cmd, err := form.sendCommand()
	if err != nil {
		w.notice = workspaceError(err)
		return
	}

	result, err := command.Execute(ctx, w.client, cmd)
	if err != nil {
		w.notice = workspaceMutationError(err, "send")
		if command.ClientFailure(err, true, "send").OutcomeUnknown {
			w.form = nil
		}
		return
	}

	// Partial sends can already have stored messages, so close the form.
	w.form = nil
	w.refresh(ctx)
	w.notice = summarizeWorkspaceSend(result, cmd)
}

func (form *workspaceForm) sendCommand() (command.Command, error) {
	body := form.fields[len(form.fields)-1].value
	args := []string{"send", "--text=" + body}
	if form.replyTo != "" {
		args = append(args, "--reply_to="+form.replyTo)
		return command.ParseCommand(args, nil)
	}

	peers := strings.Split(form.fields[0].value, ",")
	if len(peers) > 32 {
		return command.Command{}, fmt.Errorf("Give up to 32 recipients, comma separated.")
	}
	for _, peer := range peers {
		peer = strings.TrimSpace(peer)
		if peer == "" {
			return command.Command{}, fmt.Errorf("Give every address explicitly.")
		}
		args = append(args, "--to="+peer)
	}
	if strings.TrimSpace(body) == "" {
		return command.Command{}, fmt.Errorf("Enter the text.")
	}
	if timeout := strings.TrimSpace(form.fields[1].value); timeout != "" {
		if seconds, err := strconv.ParseInt(timeout, 10, 64); err != nil || seconds <= 0 {
			return command.Command{}, fmt.Errorf("Give a positive number of seconds.")
		}
		args = append(args, "--timeout_seconds="+timeout)
	}

	return command.ParseCommand(args, nil)
}

const (
	labelAddress     = "Address"
	labelRole        = "Role"
	labelDescription = "Description"
	labelFolder      = "Folder"
)

// reservedAgentKey lists the addresses the engine never renames.
func reservedAgentKey(key string) bool {
	switch key {
	case ownerAgentKey, telegramAgentKey, "master-arrow", "arrow-codex", "arrow-claude":
		return true
	}
	return false
}

func (f *workspaceForm) value(label string) (string, bool) {
	for _, field := range f.fields {
		if field.label == label {
			return strings.TrimSpace(field.value), true
		}
	}
	return "", false
}

// saveAgent sends only the fields the owner changed. The engine validates the
// address (409 when taken) and the folder; the form checks only what it can.
func (w *workspace) saveAgent(ctx context.Context, form *workspaceForm) {
	entry := form.entry

	request, problem := agentChanges(form, entry)
	if problem != "" {
		w.notice = problem
		return
	}
	if request == (engine.UpdateAgentRequest{}) {
		w.form = nil
		return
	}

	if _, err := w.client.OwnerUpdateAgent(ctx, entry.ID, request); err != nil {
		w.notice = workspaceMutationError(err, "register")
		if command.ClientFailure(err, true, "register").OutcomeUnknown {
			w.form = nil
		}
		return
	}

	w.form = nil
	name := entry.ID
	if request.Key != nil {
		name = *request.Key
		w.agentsTab.key = name
	}
	w.refresh(ctx)
	w.notice = "Saved · " + name
}

// agentChanges compares the form with the agent and returns the changed fields.
// The notice is the first reason the form cannot be sent; the request is then empty.
func agentChanges(form *workspaceForm, entry engine.Agent) (request engine.UpdateAgentRequest, notice string) {
	if address, ok := form.value(labelAddress); ok && address != entry.ID {
		if address == "" {
			return engine.UpdateAgentRequest{}, "Give an address."
		}
		request.Key = &address
	}

	if role, ok := form.value(labelRole); ok {
		if role == "" {
			return engine.UpdateAgentRequest{}, "Give a role."
		}
		if role != entry.Role {
			request.Role = &role
		}
	}

	if description, ok := form.value(labelDescription); ok && description != entry.Description {
		request.Description = &description
	}

	if folder, ok := form.value(labelFolder); ok {
		current := ""
		if entry.CWD != nil {
			current = *entry.CWD
		}
		switch {
		case folder == current:
		case folder == "":
			return engine.UpdateAgentRequest{}, "The folder cannot be cleared: give another or restore the previous one."
		case !filepath.IsAbs(folder):
			return engine.UpdateAgentRequest{}, "The folder must be an absolute path."
		default:
			request.CWD = &folder
		}
	}

	return request, ""
}

func workspaceMutationError(err error, action string) string {
	if command.ClientFailure(err, true, action).OutcomeUnknown {
		return "Outcome unknown. Refresh the registry or the history before retrying."
	}
	return workspaceError(err)
}

func summarizeWorkspaceSend(result engine.Result, cmd command.Command) string {
	var response engine.SendResult
	if json.Unmarshal(result.Body, &response) != nil {
		return "Outcome unknown. Check the history before retrying."
	}
	problem := command.ClassifySend(result, cmd.Send.To, cmd.Send.ReplyTo != "")
	var notices []string
	for _, row := range response.Results {
		switch {
		case row.ID != "":
			notices = append(notices, strings.TrimSpace(row.To+" #"+shortID(row.ID)))
		case row.Error != "":
			recipient := row.To
			if recipient == "" {
				recipient = "#" + cmd.Send.ReplyTo
			}
			notices = append(notices, strings.TrimSpace(recipient+" · "+workspaceRecipientError(row.Error)))
		}
	}
	summary := "Rejected or saved in part."
	switch {
	case problem == nil:
		summary = "Sent."
	case problem.OutcomeUnknown:
		summary = "Outcome unknown. Check the history."
	}
	return strings.Join(append([]string{summary}, notices...), " · ")
}

func workspaceRecipientError(reason wire.RecipientError) string {
	switch reason {
	case wire.RecipientNotFound:
		return "Recipient not found"
	case wire.RecipientDeliveryRejected:
		return "Rejected"
	case wire.RecipientReplyNotFound:
		return "The original request is not available"
	case wire.RecipientReplyConflict:
		return "The result conflicts with the state of the request"
	default:
		return string(reason)
	}
}

// shortID keeps a UUID recognizable in one-line notices.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8] + "…"
	}
	return id
}
