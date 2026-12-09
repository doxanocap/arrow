package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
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
		line := v.paint(inkError, fitText("Сервер недоступен: "+w.directoryError, v.width))
		body.left.rows = append([]string{line, ""}, body.left.rows...)
		if body.left.selStart >= 0 {
			body.left.selStart, body.left.selEnd = body.left.selStart+2, body.left.selEnd+2
		}
	}
	return body, hints
}

func (v workspaceView) homeBody(w *workspace) (workspaceBody, []workspaceHint) {
	col := newColumn(&w.homeTop)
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
	col.add(v.paint(inkTitle, "Ждут тебя"))
	if len(items) == 0 {
		col.add("  " + v.paint(inkMuted, "Ничего не ждёт ответа."))
	}
	selected := clampIndex(w.homeIndex, len(items))
	for i, item := range items {
		m := item.message
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		col.add(v.itemRow(i == selected, v.width, route, 30, agentInk(messageSender(m)), previewText(m.Text), item.reason, inkWaiting))
		if i == selected {
			col.mark(len(col.rows) - 1)
		}
	}

	col.add("", "")
	col.add(v.paintAll(inkMuted, flowText("Arrow передаёт поручения между сессиями Claude и Codex и показывает, что с ними стало.", v.width))...)

	hints := []workspaceHint{{key: "←→", label: "вкладки"}, {key: "n", label: "новое поручение"}, {key: "h", label: "справка"}}
	if len(items) > 0 {
		hints = append([]workspaceHint{{key: "Enter", label: "открыть", main: true}}, hints...)
	}
	return workspaceBody{left: col}, hints
}

func (v workspaceView) requestsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(46)
	now := time.Now()

	list := newColumn(&w.requestTop)
	roots := w.requestRoots()
	if len(roots) == 0 {
		list.add(v.paint(inkMuted, "Поручений пока нет."), "", v.paint(inkMuted, "n — дать первое поручение."))
	}
	selected := clampIndex(w.requestIndex, len(roots))
	for i, r := range roots {
		label, ink := requestState(r.root, now)
		if i == selected && w.chainFocus {
			// The list keeps the request marked while the detail has the focus.
			list.add(v.paint(inkAccent, "▌") + " " + fitText(previewText(r.root.Text), listWidth-2))
		} else {
			list.add(v.itemRow(i == selected, listWidth, previewText(r.root.Text), listWidth, "", "", "", ""))
		}
		route := "  " + v.agent(messageSender(r.root), 16) + v.paint(inkMuted, " → ") + v.agent(r.root.To, 16)
		list.add(padVisible(route, listWidth-textColumns(label)) + v.paint(ink, label))
		if i == selected {
			list.mark(len(list.rows) - 2)
		}
		list.add("")
	}

	detail := newColumn(&w.chainTop)
	chain := w.selectedChain()
	var hints []workspaceHint
	if len(chain) > 0 {
		v.chainDetail(w, &detail, chain, detailWidth)
	}
	if w.chainFocus {
		if action := w.mainAction(); action != "" {
			hints = append(hints, workspaceHint{key: "Enter", label: action, main: true})
		}
		hints = append(hints, workspaceHint{key: "↑↓", label: "сообщение"}, workspaceHint{key: "Esc", label: "к списку"})
	} else {
		if len(roots) > 0 {
			hints = append(hints, workspaceHint{key: "Enter", label: "открыть", main: true})
		}
		hints = append(hints, workspaceHint{key: "n", label: "новое поручение"}, workspaceHint{key: "←→", label: "вкладки"})
	}
	return workspaceBody{left: list, right: detail, split: true, leftWidth: listWidth, focusRight: w.chainFocus}, hints
}

// chainDetail draws the request as a tree and the selected message in full.
func (v workspaceView) chainDetail(w *workspace, col *workspaceColumn, chain []chainRow, width int) {
	now := time.Now()
	root := chain[0].message
	col.add(v.paint(inkTitle, fitText(previewText(root.Text), width)))
	col.add("")

	prefixes := treePrefixes(chain)
	selected := -1
	if w.chainFocus {
		selected = clampIndex(w.chainIndex, len(chain))
	}
	for i, row := range chain {
		m := row.message
		label, ink := messageState(m, now)
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		if i == selected {
			col.add(v.paint(inkSelection, padRight(fitText("› "+prefixes[i]+route+"  "+label, width), width)))
			col.mark(len(col.rows) - 1)
		} else {
			head := "  " + v.paint(inkMuted, prefixes[i]) + v.agent(messageSender(m), 18) + v.paint(inkMuted, " → ") + v.agent(m.To, 18)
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
		return "принять"
	case w.canReply(m):
		return "ответить"
	case canAck(m):
		return "подтвердить"
	default:
		return ""
	}
}

func (v workspaceView) agentsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(26)

	list := newColumn(&w.agentTop)
	if len(w.agents) == 0 {
		list.add(v.paint(inkMuted, "Агентов пока нет."))
	}
	selected := clampIndex(w.agentIndex, len(w.agents))
	for i, agent := range w.agents {
		switch {
		case i == selected && w.mailFocus:
			list.add(v.paint(inkAccent, "▌") + " " + v.agent(agent.ID, listWidth-2))
		case i == selected:
			list.add(v.paint(inkSelection, padRight(fitText("› "+agentLabel(agent.ID), listWidth), listWidth)))
		default:
			list.add("  " + v.agent(agent.ID, listWidth-2))
		}
		if i == selected {
			list.mark(len(list.rows) - 1)
		}
	}

	detail := newColumn(&w.mailTop)
	if len(w.agents) > 0 {
		agent := w.agents[selected]
		detail.add(v.paint(agentInk(agent.ID), fitText(agentLabel(agent.ID), detailWidth)))
		switch agent.ID {
		case ownerAgentKey:
			detail.add(v.paint(inkMuted, fitText("Это ты в окне Arrow.", detailWidth)))
		case telegramAgentKey:
			detail.add(v.paint(inkMuted, fitText("Это ты с телефона, через Telegram.", detailWidth)))
		}
		detail.add(v.field("Адрес   ", agent.ID, detailWidth)...)
		detail.add(v.field("Роль    ", agent.Role, detailWidth)...)
		if agent.Harness != "" {
			detail.add(v.field("Среда   ", agent.Harness, detailWidth)...)
		}
		description := agent.Description
		if description == "" {
			description = "не задано"
		}
		detail.add(v.field("Описание", description, detailWidth)...)
		folder := "не задана"
		if agent.CWD != nil && *agent.CWD != "" {
			folder = *agent.CWD
		}
		detail.add(v.field("Папка   ", folder, detailWidth)...)
		detail.add("")

		in, out := " Входящие ", " Исходящие "
		if w.mailOut {
			detail.add(v.paint(inkDim, in) + " " + v.paint(inkTab, out))
		} else {
			detail.add(v.paint(inkTab, in) + " " + v.paint(inkDim, out))
		}
		mail := w.agentMail()
		if len(mail) == 0 {
			detail.add(v.paint(inkMuted, "Писем нет."))
		}
		now := time.Now()
		mailSelected := -1
		if w.mailFocus {
			mailSelected = clampIndex(w.mailIndex, len(mail))
		}
		for i, m := range mail {
			peer := m.To
			arrow := "→ "
			if !w.mailOut {
				peer, arrow = messageSender(m), "← "
			}
			label, ink := messageState(m, now)
			name := arrow + agentLabel(peer)
			text := shortStamp(m.SentAt) + "  " + previewText(m.Text)
			detail.add(v.itemRow(i == mailSelected, detailWidth, name, 18, agentInk(peer), text, padRight(label, stateWidth), ink))
			if i == mailSelected {
				detail.mark(len(detail.rows) - 1)
			}
		}
	}

	var hints []workspaceHint
	if w.mailFocus {
		hints = []workspaceHint{{key: "Enter", label: "открыть поручение", main: true}, {key: "Tab", label: "входящие / исходящие"}, {key: "Esc", label: "к списку"}}
	} else {
		hints = []workspaceHint{{key: "Enter", label: "почта", main: true}, {key: "e", label: "изменить роль"}, {key: "Tab", label: "входящие / исходящие"}, {key: "←→", label: "вкладки"}}
	}
	return workspaceBody{left: list, right: detail, split: true, leftWidth: listWidth, focusRight: w.mailFocus}, hints
}

func (v workspaceView) settingsBody(w *workspace) (workspaceBody, []workspaceHint) {
	listWidth, detailWidth := v.splitWidths(18)

	list := newColumn(&w.settingsTop)
	for i, title := range settingsTitles {
		section := settingsSection(i)
		switch {
		case section == w.section && w.settingsFocus:
			list.add(v.paint(inkAccent, "▌") + " " + title)
		case section == w.section:
			list.add(v.paint(inkSelection, padRight("› "+title, listWidth)))
		default:
			list.add("  " + title)
		}
		if section == w.section {
			list.mark(len(list.rows) - 1)
		}
	}

	detail := newColumn(&w.detailTop)
	var hints []workspaceHint
	switch w.section {
	case sectionServer:
		hints = v.serverDetail(w, &detail, detailWidth)
	case sectionTelegram:
		hints = v.telegramDetail(w, &detail, detailWidth)
	case sectionLogs:
		hints = v.logsDetail(w, &detail, detailWidth)
	case sectionTimeouts:
		v.timeoutsDetail(w, &detail, detailWidth)
	case sectionHelp:
		v.helpDetail(&detail, detailWidth)
	}
	// A narrow terminal shows the sections alone: Enter opens one before it acts.
	if len(hints) == 0 || (w.narrow && !w.settingsFocus && !w.telegram.busy() && !w.restart.open) {
		hints = []workspaceHint{{key: "↑↓", label: "раздел"}, {key: "←→", label: "вкладки"}}
		if w.narrow {
			hints = append([]workspaceHint{{key: "Enter", label: "открыть", main: true}}, hints...)
		}
	}
	focus := w.settingsFocus || w.telegram.busy() || w.restart.open
	return workspaceBody{left: list, right: detail, split: true, leftWidth: listWidth, focusRight: focus}, hints
}

func (v workspaceView) serverDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	s := w.system
	server := "работает · " + localConnection()
	if w.directoryError != "" {
		server = "недоступен: " + w.directoryError
	}
	label := func(s string) string { return padRight(s, 12) }
	col.add(v.field(label("Сервер"), server, width)...)
	if s.statusErr != "" {
		col.add(v.field(label("Сборка"), s.statusErr, width)...)
	} else {
		build := clientVersion
		if s.builtAt != "" {
			build += " · " + localStamp(s.builtAt)
		}
		if len(s.revision) >= 7 {
			build += " · " + s.revision[:7]
		}
		col.add(v.field(label("Сборка"), build, width)...)
	}
	master := ""
	if w.status != nil {
		master = w.status.Master
	}
	col.add(v.field(label("Мастер"), joinParts(master, builtinState(w.status, master)), width)...)
	for _, key := range []string{"arrow-claude", "arrow-codex"} {
		col.add(v.field(label(key), builtinState(w.status, key), width)...)
	}

	col.add("")
	if !w.restart.open {
		col.add(v.paintAll(inkMuted, flowText("Перезапуск применяет config.env и прерывает текущие ходы агентов.", width))...)
		return []workspaceHint{{key: "Enter", label: "перезапустить", main: true}, {key: "↑↓", label: "раздел"}, {key: "←→", label: "вкладки"}}
	}
	col.add(v.paint(inkTitle, "Перезапустить сервер?"))
	if w.restart.claudeTurn {
		col.add(v.paintAll(inkError, flowText("Сейчас идёт ход claude -p: перезапуск оборвёт его.", width))...)
	} else {
		col.add(v.paint(inkMuted, "Ходов claude -p нет."))
	}
	return []workspaceHint{{key: "Enter", label: "перезапустить", main: true}, {key: "Esc", label: "отмена"}}
}

// builtinState reads a built-in agent's availability from /status.
func builtinState(status *engine.Status, key string) string {
	if status == nil || key == "" {
		return ""
	}
	for _, agent := range status.Agents {
		if agent.Key == key {
			if agent.Available {
				return "доступен"
			}
			return "недоступен: " + oneLine(deref(agent.Error))
		}
	}
	return ""
}

func (v workspaceView) logsDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	s := w.system
	title := "Журнал сервера"
	if s.errorsOnly {
		title += " · только ошибки"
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
	w.scroll = min(w.scroll, max(0, len(logs)-room))
	end := len(logs) - w.scroll
	col.add(logs[max(0, end-room):end]...)
	if len(logs) == 0 {
		col.add(v.paint(inkMuted, "Записей нет."))
	}
	if w.settingsFocus {
		return []workspaceHint{{key: "↑↓", label: "прокрутка"}, {key: "Tab", label: "только ошибки"}, {key: "Esc", label: "к разделам"}}
	}
	return []workspaceHint{{key: "Enter", label: "листать", main: true}, {key: "↑↓", label: "раздел"}, {key: "←→", label: "вкладки"}}
}

func (v workspaceView) timeoutsDetail(w *workspace, col *workspaceColumn, width int) {
	s := w.system
	col.add(v.section(fmt.Sprintf("Просроченные · %d", len(s.timeouts)), width))
	switch {
	case s.timeoutsErr != "":
		col.add(v.paint(inkError, fitText(s.timeoutsErr, width)))
	case len(s.timeouts) == 0:
		col.add(v.paint(inkMuted, "Просроченных поручений нет."))
	}
	for _, m := range s.timeouts {
		deadline := ""
		if m.TimeoutAt != nil {
			deadline = "срок " + shortStamp(*m.TimeoutAt)
		}
		route := agentLabel(messageSender(m)) + " → " + agentLabel(m.To)
		col.add(v.itemRow(false, width, route, 26, agentInk(messageSender(m)), previewText(m.Text), deadline, inkError))
	}
}

func (v workspaceView) helpDetail(col *workspaceColumn, width int) {
	col.add(flowText("Arrow передаёт поручения между сессиями Claude и Codex. Поручение — это задача от начала до конца: кто поручил, кому передали, записки, итог и подтверждение.", width)...)
	col.add("", v.paint(inkTitle, "Вкладки"))
	for _, row := range [][2]string{
		{"Главная", "что ждёт тебя"},
		{"Поручения", "все поручения команды и их цепочки"},
		{"Агенты", "кто в команде, его почта и роль"},
		{"Настройки", "сервер, Telegram, журнал, просроченные"},
	} {
		col.add("  " + v.paint(inkAccent, padRight(row[0], 11)) + fitText(row[1], width-13))
	}
	col.add("", v.paint(inkTitle, "Клавиши"))
	for _, row := range [][2]string{
		{"←→", "вкладки"},
		{"↑↓", "выбор в списке"},
		{"Enter", "главное действие, его название внизу"},
		{"Esc", "назад"},
		{"n", "новое поручение"},
		{"e", "изменить роль агента на вкладке «Агенты»"},
		{"Tab", "входящие или исходящие в почте"},
		{"h", "эта справка"},
		{"q", "выход, также Ctrl-C"},
	} {
		col.add("  " + v.paint(inkAccent, padRight(row[0], 7)) + fitText(row[1], width-9))
	}
	col.add("", v.paint(inkMuted, fitText("Буквы работают и в русской раскладке. Команды для агентов: arrow cli --help", width)))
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
		col.add(v.field("Ответ на", previewText(form.replyText), v.width)...)
		col.add("")
	}
	hints := []workspaceHint{{key: "Ctrl-S", label: "сохранить", main: true}, {key: "Tab", label: "поле"}, {key: "Esc", label: "отменить"}}
	for i, field := range form.fields {
		label := "  " + field.label
		value := field.value
		ink := inkMuted
		if i == form.index {
			label, ink = "› "+field.label, inkAccent
			value += "▏"
			if field.multiline {
				hints = []workspaceHint{{key: "Ctrl-S", label: "сохранить", main: true}, {key: "Ctrl-J", label: "строка"}, {key: "Esc", label: "отменить"}}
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
	parts := []string{"отправлено " + shortStamp(m.SentAt)}
	if m.ReceivedAt != nil {
		parts = append(parts, "принято "+shortStamp(*m.ReceivedAt))
	}
	if m.RespondedAt != nil {
		parts = append(parts, "итог "+shortStamp(*m.RespondedAt))
	}
	if m.AckAt != nil {
		parts = append(parts, "подтверждено "+shortStamp(*m.AckAt))
	}
	if m.TimeoutAt != nil {
		parts = append(parts, "срок "+shortStamp(*m.TimeoutAt))
	}
	if m.DeliveryState != nil && *m.DeliveryState == "rejected" {
		parts = append(parts, "доставка отклонена")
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
	case types.MessageRequest:
		return "Поручение"
	case types.MessageResponse:
		return "Итог"
	case types.MessageSteer:
		return "Записка"
	default:
		return string(m.Type)
	}
}

func textOrEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(без текста)"
	}
	return s
}

func localStamp(s string) string {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Local().Format("02.01 15:04")
	}
	return oneLine(s)
}

// shortStamp omits today's date.
func shortStamp(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return oneLine(s)
	}
	t = t.Local()
	if y, m, d := t.Date(); y == time.Now().Year() && m == time.Now().Month() && d == time.Now().Day() {
		return t.Format("15:04")
	}
	return t.Format("02.01 15:04")
}
