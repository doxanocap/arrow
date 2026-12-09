package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine/wire"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

const masterAgentKey = "master-arrow"

// stateWidth fits the longest state label, so the column does not jump between rows.
const stateWidth = 18

// body draws the current tab, or the form or first run over it, with the footer keys.
func (w *workspace) body(v workspaceView) (workspaceBody, []workspaceHint) {
	switch {
	case w.onboard != nil:
		return v.onboardingBody(w)
	case w.form != nil:
		return v.formBody(w)
	}
	var body workspaceBody
	var hints []workspaceHint
	switch w.tab {
	case tabRequests:
		body, hints = v.requestsBody(w)
	case tabAgents:
		body, hints = v.agentsBody(w)
	case tabSettings:
		body, hints = v.settingsBody(w)
	default:
		body, hints = v.homeBody(w)
	}
	if w.directoryError != "" {
		line := v.paint(inkError, fitText("Server unavailable: "+w.directoryError, v.width))
		body.left.rows = append([]string{line, ""}, body.left.rows...)
		if body.left.selStart >= 0 {
			body.left.selStart, body.left.selEnd = body.left.selStart+2, body.left.selEnd+2
		}
	}
	return body, hints
}

func (v workspaceView) homeBody(w *workspace) (workspaceBody, []workspaceHint) {
	col := newColumn(&w.homeTab.top)
	if w.identityHint != "" {
		col.add(v.paint(inkMuted, fitText(w.identityHint, v.width)))
	}
	if reason := w.attention(); reason != "" {
		col.add(v.paint(inkNotice, fitText(reason, v.width)))
	}
	if w.historyError != "" {
		col.add(v.paint(inkError, fitText(w.historyError, v.width)))
	}
	if len(col.rows) > 0 {
		col.add("")
	}

	items := w.waitingItems()
	col.add(v.paint(inkTitle, "Waiting for you"))
	if len(items) == 0 {
		col.add("  " + v.paint(inkMuted, "Nothing is waiting for an answer."))
	}
	selected := clampIndex(w.homeTab.index, len(items))
	for i, item := range items {
		m := item.message
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		col.add(v.itemRow(i == selected, v.width, route, 30, agentInk(messageSender(m)), previewText(m.Text), item.reason, inkWaiting))
		if i == selected {
			col.mark(len(col.rows) - 1)
		}
	}

	col.add("", "")
	col.add(v.paintAll(inkMuted, flowText("Arrow passes requests between Claude and Codex sessions and shows what happened to them.", v.width))...)

	hints := []workspaceHint{{key: "←→", label: "tabs"}, {key: "n", label: "new request"}, {key: "h", label: "help"}}
	if len(items) > 0 {
		hints = append([]workspaceHint{{key: "Enter", label: "open", main: true}}, hints...)
	}
	return workspaceBody{left: col}, hints
}

func (v workspaceView) requestsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(46)
	now := time.Now()

	list := newColumn(&w.requestsTab.top)
	roots := w.requestRoots()
	if len(roots) == 0 {
		list.add(v.paint(inkMuted, "No requests yet."), "", v.paint(inkMuted, "n: give the first request."))
	}
	selected := clampIndex(w.requestsTab.index, len(roots))
	for i, r := range roots {
		label, ink := requestState(r.root, now)
		if i == selected && w.requestsTab.chainFocus {
			// The list keeps the request marked while the detail has the focus.
			list.add(v.paint(inkAccent, "▌") + " " + fitText(previewText(r.root.Text), listWidth-2))
		} else {
			list.add(v.itemRow(i == selected, listWidth, previewText(r.root.Text), listWidth, "", "", "", ""))
		}
		route := "  " + v.entry(messageSender(r.root), 16) + v.paint(inkMuted, " → ") + v.entry(r.root.To, 16)
		list.add(padVisible(route, listWidth-textColumns(label)) + v.paint(ink, label))
		if i == selected {
			list.mark(len(list.rows) - 2)
		}
		list.add("")
	}

	detail := newColumn(&w.requestsTab.chainTop)
	chain := w.selectedChain()
	var hints []workspaceHint
	if len(chain) > 0 {
		v.chainDetail(w, &detail, chain, detailWidth)
	}
	if w.requestsTab.chainFocus {
		if action := w.mainAction(); action != "" {
			hints = append(hints, workspaceHint{key: "Enter", label: action, main: true})
		}
		hints = append(hints, workspaceHint{key: "↑↓", label: "message"}, workspaceHint{key: "Esc", label: "to list"})
	} else {
		if len(roots) > 0 {
			hints = append(hints, workspaceHint{key: "Enter", label: "open", main: true})
		}
		hints = append(hints, workspaceHint{key: "n", label: "new request"}, workspaceHint{key: "←→", label: "tabs"})
	}
	return workspaceBody{left: list, right: detail, split: true, leftWidth: listWidth, focusRight: w.requestsTab.chainFocus}, hints
}

// chainDetail draws the request as a tree and the selected message in full.
func (v workspaceView) chainDetail(w *workspace, col *workspaceColumn, chain []chainRow, width int) {
	now := time.Now()
	root := chain[0].message
	col.add(v.paint(inkTitle, fitText(previewText(root.Text), width)))
	col.add("")

	prefixes := treePrefixes(chain)
	selected := -1
	if w.requestsTab.chainFocus {
		selected = clampIndex(w.requestsTab.chainIndex, len(chain))
	}
	for i, row := range chain {
		m := row.message
		label, ink := messageState(m, now)
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		if i == selected {
			col.add(v.paint(inkSelection, padRight(fitText("› "+prefixes[i]+route+"  "+label, width), width)))
			col.mark(len(col.rows) - 1)
		} else {
			head := "  " + v.paint(inkMuted, prefixes[i]) + v.entry(messageSender(m), 18) + v.paint(inkMuted, " → ") + v.entry(m.To, 18)
			col.add(padVisible(head, width-textColumns(label)) + v.paint(ink, label))
		}
		// The root's text is the title above and the body below.
		if i > 0 {
			indent := strings.Repeat(" ", 2+textColumns(prefixes[i]))
			col.add(indent + v.paint(inkMuted, fitText(previewText(m.Text), width-len(indent))))
		}
	}

	shown := root
	if selected >= 0 {
		shown = chain[selected].message
	}
	col.add("", v.section(messageKind(shown)+" · "+agentLabel(messageSender(shown))+" → "+agentLabel(shown.To), width))
	col.add(flowText(textOrEmpty(shown.Text), width)...)
	col.add(v.paint(inkMuted, fitText(messageTimeline(shown), width)))
}

// mainAction names what Enter does for the chain node in focus, or nothing.
func (w *workspace) mainAction() string {
	m, ok := w.selectedMessage()
	switch {
	case !ok || !w.isIncoming(m):
		return ""
	case canTake(m):
		return "take"
	case w.canReply(m):
		return "reply"
	case canAck(m):
		return "acknowledge"
	default:
		return ""
	}
}

func (v workspaceView) agentsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(26)
	selected := clampIndex(w.agentsTab.index, len(w.agents))

	body := workspaceBody{
		left:       v.agentList(w, selected, listWidth),
		right:      v.agentDetail(w, selected, detailWidth),
		split:      true,
		leftWidth:  listWidth,
		focusRight: w.agentsTab.mailFocus,
	}

	return body, agentHints(w.agentsTab.mailFocus)
}

// agentList is the left column: every agent, the selected one marked.
func (v workspaceView) agentList(w *workspace, selected, width int) workspaceColumn {
	list := newColumn(&w.agentsTab.top)
	if len(w.agents) == 0 {
		list.add(v.paint(inkMuted, "No agents yet."))
	}

	for i, entry := range w.agents {
		switch {
		case i == selected && w.agentsTab.mailFocus:
			list.add(v.paint(inkAccent, "▌") + " " + v.entry(entry.ID, width-2))
		case i == selected:
			list.add(v.paint(inkSelection, padRight(fitText("› "+agentLabel(entry.ID), width), width)))
		default:
			list.add("  " + v.entry(entry.ID, width-2))
		}
		if i == selected {
			list.mark(len(list.rows) - 1)
		}
	}

	return list
}

// agentDetail is the right column: the selected agent's card and its mailbox.
func (v workspaceView) agentDetail(w *workspace, selected, width int) workspaceColumn {
	detail := newColumn(&w.agentsTab.mailTop)
	if len(w.agents) == 0 {
		return detail
	}

	v.agentCard(&detail, w.agents[selected], width)
	detail.add("")
	v.agentMailbox(&detail, w, width)

	return detail
}

// agentCard adds the address, role, harness, description and folder of an agent.
func (v workspaceView) agentCard(detail *workspaceColumn, entry engine.Agent, width int) {
	detail.add(v.paint(agentInk(entry.ID), fitText(agentLabel(entry.ID), width)))

	switch entry.ID {
	case ownerAgentKey:
		detail.add(v.paint(inkMuted, fitText("This is you in the Arrow window.", width)))
	case telegramAgentKey:
		detail.add(v.paint(inkMuted, fitText("This is you on the phone, through Telegram.", width)))
	}

	detail.add(v.field("Address    ", entry.ID, width)...)
	detail.add(v.field("Role       ", entry.Role, width)...)
	if entry.Harness != "" {
		detail.add(v.field("Harness    ", entry.Harness, width)...)
	}
	detail.add(v.field("Description", orNotSet(entry.Description), width)...)

	folder := ""
	if entry.CWD != nil {
		folder = *entry.CWD
	}
	detail.add(v.field("Folder     ", orNotSet(folder), width)...)
}

// agentMailbox adds the incoming or outgoing messages of the selected agent.
func (v workspaceView) agentMailbox(detail *workspaceColumn, w *workspace, width int) {
	incoming, outgoing := " Incoming ", " Outgoing "
	if w.agentsTab.mailOut {
		detail.add(v.paint(inkDim, incoming) + " " + v.paint(inkTab, outgoing))
	} else {
		detail.add(v.paint(inkTab, incoming) + " " + v.paint(inkDim, outgoing))
	}

	mail := w.agentMail()
	if len(mail) == 0 {
		detail.add(v.paint(inkMuted, "No messages."))
	}

	mailSelected := -1
	if w.agentsTab.mailFocus {
		mailSelected = clampIndex(w.agentsTab.mailIndex, len(mail))
	}

	now := time.Now()
	for i, m := range mail {
		peer, arrow := m.To, "→ "
		if !w.agentsTab.mailOut {
			peer, arrow = messageSender(m), "← "
		}
		label, ink := messageState(m, now)
		name := arrow + agentLabel(peer)
		text := shortStamp(m.SentAt) + "  " + previewText(m.Text)

		detail.add(v.itemRow(i == mailSelected, width, name, 18, agentInk(peer), text, padRight(label, stateWidth), ink))
		if i == mailSelected {
			detail.mark(len(detail.rows) - 1)
		}
	}
}

// agentHints is the footer of the Agents tab: the mailbox has its own keys.
func agentHints(mailFocus bool) []workspaceHint {
	if mailFocus {
		return []workspaceHint{
			{key: "Enter", label: "open request", main: true},
			{key: "Tab", label: "incoming / outgoing"},
			{key: "Esc", label: "to list"},
		}
	}

	return []workspaceHint{
		{key: "Enter", label: "mailbox", main: true},
		{key: "e", label: "edit"},
		{key: "Tab", label: "incoming / outgoing"},
		{key: "←→", label: "tabs"},
	}
}

// orNotSet shows "not set" for an empty value.
func orNotSet(value string) string {
	if value == "" {
		return "not set"
	}

	return value
}

func (v workspaceView) settingsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(18)

	list := newColumn(&w.settingsTab.top)
	for i, title := range settingsTitles {
		section := settingsSection(i)
		switch {
		case section == w.settingsTab.section && w.settingsTab.focus:
			list.add(v.paint(inkAccent, "▌") + " " + title)
		case section == w.settingsTab.section:
			list.add(v.paint(inkSelection, padRight("› "+title, listWidth)))
		default:
			list.add("  " + title)
		}
		if section == w.settingsTab.section {
			list.mark(len(list.rows) - 1)
		}
	}

	detail := newColumn(&w.settingsTab.detailTop)
	var hints []workspaceHint
	switch w.settingsTab.section {
	case sectionServer:
		hints = v.serverDetail(w, &detail, detailWidth)
	case sectionTelegram:
		hints = v.telegramDetail(w, &detail, detailWidth)
	case sectionLogs:
		hints = v.logsDetail(w, &detail, detailWidth)
	case sectionTimeouts:
		hints = v.timeoutsDetail(w, &detail, detailWidth)
	case sectionHelp:
		v.helpDetail(&detail, detailWidth)
	}
	// A narrow terminal shows the sections alone: Enter opens one before it acts.
	if len(hints) == 0 || (w.narrow && !w.settingsTab.focus && !w.telegram.busy() && !w.settingsTab.restart.open) {
		hints = []workspaceHint{{key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
		if w.narrow {
			hints = append([]workspaceHint{{key: "Enter", label: "open", main: true}}, hints...)
		}
	}
	focus := w.settingsTab.focus || w.telegram.busy() || w.settingsTab.restart.open || w.system.closeAsk
	return workspaceBody{left: list, right: detail, split: true, leftWidth: listWidth, focusRight: focus}, hints
}

func (v workspaceView) serverDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	s := w.system
	server := "running · " + home.LocalConnection()
	if w.directoryError != "" {
		server = "unavailable: " + w.directoryError
	}
	label := func(s string) string { return padRight(s, 12) }
	col.add(v.field(label("Server"), server, width)...)
	if s.statusErr != "" {
		col.add(v.field(label("Build"), s.statusErr, width)...)
	} else {
		build := home.ClientVersion
		if s.builtAt != "" {
			build += " · " + localStamp(s.builtAt)
		}
		if len(s.revision) >= 7 {
			build += " · " + s.revision[:7]
		}
		col.add(v.field(label("Build"), build, width)...)
	}
	master := ""
	if w.status != nil {
		master = w.status.Master
	}
	col.add(v.field(label("Master"), joinParts(master, builtinState(w.status, master)), width)...)
	for _, key := range []string{"arrow-claude", "arrow-codex"} {
		col.add(v.field(label(key), builtinState(w.status, key), width)...)
	}

	col.add("")
	if !w.settingsTab.restart.open {
		col.add(v.paintAll(inkMuted, flowText("A restart applies config.env and cuts off running agent turns.", width))...)
		return []workspaceHint{{key: "Enter", label: "restart", main: true}, {key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
	}
	col.add(v.paint(inkTitle, "Restart the server?"))
	if w.settingsTab.restart.claudeTurn {
		col.add(v.paintAll(inkError, flowText("A claude -p turn is running: a restart will cut it off.", width))...)
	} else {
		col.add(v.paint(inkMuted, "No claude -p turns are running."))
	}
	return []workspaceHint{{key: "Enter", label: "restart", main: true}, {key: "Esc", label: "cancel"}}
}

// builtinState reads a built-in agent's availability from /status.
func builtinState(status *engine.Status, key string) string {
	if status == nil || key == "" {
		return ""
	}
	for _, entry := range status.Agents {
		if entry.Key == key {
			if entry.Available {
				return "available"
			}
			return "unavailable: " + terminal.OneLine(deref(entry.Error))
		}
	}
	return ""
}

func (v workspaceView) logsDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	s := w.system
	title := "Server log"
	if s.errorsOnly {
		title += " · errors only"
	}
	col.add(v.section(title, width))
	if s.logErr != "" {
		col.add(v.paint(inkError, fitText(s.logErr, width)))
		return nil
	}
	var logs []string
	for _, line := range s.logs {
		if s.errorsOnly && line.level != "ERROR" && line.level != "WARN" {
			continue
		}
		logs = append(logs, v.logRow(line, width))
	}
	// The journal shows its newest lines; scroll counts back from the end.
	room := max(3, v.height-len(col.rows))
	w.settingsTab.scroll = min(w.settingsTab.scroll, max(0, len(logs)-room))
	end := len(logs) - w.settingsTab.scroll
	col.add(logs[max(0, end-room):end]...)
	if len(logs) == 0 {
		col.add(v.paint(inkMuted, "No records."))
	}
	if w.settingsTab.focus {
		return []workspaceHint{{key: "↑↓", label: "scroll"}, {key: "Tab", label: "errors only"}, {key: "Esc", label: "to sections"}}
	}
	return []workspaceHint{{key: "Enter", label: "browse", main: true}, {key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
}

func (v workspaceView) timeoutsDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	s := w.system
	col.add(v.section(fmt.Sprintf("Overdue · %d", len(s.timeouts)), width))
	switch {
	case s.timeoutsErr != "":
		col.add(v.paint(inkError, fitText(s.timeoutsErr, width)))
	case len(s.timeouts) == 0:
		col.add(v.paint(inkMuted, "No overdue requests."))
	}
	for i, m := range s.timeouts {
		deadline := ""
		if m.TimeoutAt != nil {
			deadline = "deadline " + shortStamp(*m.TimeoutAt)
		}
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		selected := w.settingsTab.focus && i == clampIndex(s.overdueIndex, len(s.timeouts))
		col.add(v.itemRow(selected, width, route, 26, agentInk(messageSender(m)), previewText(m.Text), deadline, inkError))
	}
	switch {
	case s.closeAsk:
		col.add("", v.paint(inkTitle, "Close this request without a reply?"))
		col.add(v.paintAll(inkMuted, flowText("The recipient stops waiting for it. This cannot be undone.", width))...)
		return []workspaceHint{{key: "Enter", label: "close", main: true}, {key: "Esc", label: "cancel"}}
	case w.settingsTab.focus && len(s.timeouts) > 0:
		return []workspaceHint{{key: "Enter", label: "close", main: true}, {key: "↑↓", label: "select"}, {key: "Esc", label: "to sections"}}
	case len(s.timeouts) > 0:
		return []workspaceHint{{key: "Enter", label: "select", main: true}, {key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
	}
	return nil
}

func (v workspaceView) helpDetail(col *workspaceColumn, width int) {
	col.add(flowText("Arrow passes requests between Claude and Codex sessions. A request is a task from start to end: who asked, who got it, steers, the result and the acknowledgement.", width)...)
	col.add("", v.paint(inkTitle, "Tabs"))
	for _, row := range [][2]string{
		{"Home", "what waits for you"},
		{"Requests", "all team requests and their chains"},
		{"Agents", "who is on the team, their mailbox and role"},
		{"Settings", "server, Telegram, log, overdue"},
	} {
		col.add("  " + v.paint(inkAccent, padRight(row[0], 11)) + fitText(row[1], width-13))
	}
	col.add("", v.paint(inkTitle, "Keys"))
	for _, row := range [][2]string{
		{"←→", "tabs"},
		{"↑↓", "select in the list"},
		{"Enter", "the main action, named at the bottom"},
		{"Esc", "back"},
		{"n", "new request"},
		{"e", "edit the agent on the Agents tab"},
		{"Tab", "incoming or outgoing in a mailbox"},
		{"h", "this help"},
		{"q", "quit, also Ctrl-C"},
	} {
		col.add("  " + v.paint(inkAccent, padRight(row[0], 7)) + fitText(row[1], width-9))
	}
	col.add("", v.paint(inkMuted, fitText("Letter keys also work in the Russian layout. Agent commands: arrow cli --help", width)))
}

func (v workspaceView) logRow(line logLine, width int) string {
	if line.stamp == "" && line.level == "" {
		return fitText(line.text, width)
	}
	level := strings.ToLower(line.level)
	ink := inkMuted
	switch line.level {
	case "ERROR":
		ink = inkError
	case "WARN":
		ink = inkNotice
	}
	text := fitText(line.text, max(0, width-16))
	if line.level == "ERROR" {
		text = v.paint(inkError, text)
	}
	return v.paint(inkMuted, padRight(line.stamp, 8)) + " " + v.paint(ink, padRight(level, 6)) + " " + text
}

func (v workspaceView) formBody(w *workspace) (workspaceBody, []workspaceHint) {
	form := w.form
	col := newColumn(nil)
	col.add(v.paint(inkAccent, fitText(form.title, v.width)), "")
	if form.replyTo != "" {
		col.add(v.field("Reply to", previewText(form.replyText), v.width)...)
		col.add("")
	}
	hints := []workspaceHint{{key: "Ctrl-S", label: "save", main: true}, {key: "Tab", label: "field"}, {key: "Esc", label: "cancel"}}
	for i, field := range form.fields {
		label := "  " + field.label
		value := field.value
		ink := inkMuted
		if i == form.index {
			label, ink = "› "+field.label, inkAccent
			value += "▏"
			if field.multiline {
				hints = []workspaceHint{{key: "Ctrl-S", label: "save", main: true}, {key: "Ctrl-J", label: "line"}, {key: "Esc", label: "cancel"}}
			}
		}
		start := len(col.rows)
		col.add(v.paint(ink, fitText(label, v.width)))
		for _, line := range flowText(value, v.width-2) {
			col.add("  " + line)
		}
		col.add("")
		if i == form.index {
			col.mark(start)
		}
	}
	return workspaceBody{left: col}, hints
}

func messageTimeline(m engine.Message) string {
	parts := []string{"sent " + shortStamp(m.SentAt)}
	if m.ReceivedAt != nil {
		parts = append(parts, "taken "+shortStamp(*m.ReceivedAt))
	}
	if m.RespondedAt != nil {
		parts = append(parts, "result "+shortStamp(*m.RespondedAt))
	}
	if m.AckAt != nil {
		parts = append(parts, "acknowledged "+shortStamp(*m.AckAt))
	}
	if m.TimeoutAt != nil {
		parts = append(parts, "deadline "+shortStamp(*m.TimeoutAt))
	}
	if m.DeliveryState != nil && *m.DeliveryState == "rejected" {
		parts = append(parts, "delivery rejected")
	}
	return strings.Join(parts, " · ")
}

// treePrefixes draws the branches of a depth-first chain listing.
func treePrefixes(rows []chainRow) []string {
	laterAt := func(i, depth int) bool {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].depth < depth {
				return false
			}
			if rows[j].depth == depth {
				return true
			}
		}
		return false
	}
	prefixes := make([]string, len(rows))
	for i, row := range rows {
		if row.depth == 0 {
			continue
		}
		var b strings.Builder
		for d := 1; d < row.depth; d++ {
			if laterAt(i, d) {
				b.WriteString("│ ")
			} else {
				b.WriteString("  ")
			}
		}
		if laterAt(i, row.depth) {
			b.WriteString("├ ")
		} else {
			b.WriteString("└ ")
		}
		prefixes[i] = b.String()
	}
	return prefixes
}

type chainRow struct {
	message engine.Message
	depth   int
}

func chainRows(messages []engine.Message) []chainRow {
	ids := make(map[string]bool, len(messages))
	children := make(map[string][]engine.Message)
	var roots []engine.Message
	for _, m := range messages {
		ids[m.ID] = true
	}
	for _, m := range messages {
		if m.ParentUID != nil && ids[*m.ParentUID] && *m.ParentUID != m.ID {
			children[*m.ParentUID] = append(children[*m.ParentUID], m)
		} else {
			roots = append(roots, m)
		}
	}

	rows := make([]chainRow, 0, len(messages))
	seen := make(map[string]bool, len(messages))
	var visit func(engine.Message, int)
	visit = func(m engine.Message, depth int) {
		if seen[m.ID] {
			return
		}
		seen[m.ID] = true
		rows = append(rows, chainRow{message: m, depth: depth})
		for _, child := range children[m.ID] {
			visit(child, depth+1)
		}
	}
	for _, m := range roots {
		visit(m, 0)
	}
	for _, m := range messages {
		visit(m, 0)
	}
	return rows
}

func messageKind(m engine.Message) string {
	switch m.Type {
	case wire.MessageRequest:
		return "Request"
	case wire.MessageResponse:
		return "Result"
	case wire.MessageSteer:
		return "Steer"
	default:
		return string(m.Type)
	}
}

func textOrEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(no text)"
	}
	return s
}

func localStamp(s string) string {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Local().Format("02.01 15:04")
	}
	return terminal.OneLine(s)
}

// shortStamp omits today's date.
func shortStamp(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return terminal.OneLine(s)
	}
	t = t.Local()
	if y, m, d := t.Date(); y == time.Now().Year() && m == time.Now().Month() && d == time.Now().Day() {
		return t.Format("15:04")
	}
	return t.Format("02.01 15:04")
}
