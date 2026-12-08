package app

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

const masterAgentKey = "master-arrow"

// workspacePane is the body of one screen. selStart..selEnd is the range kept visible.
type workspacePane struct {
	title    string
	right    string
	rightInk string
	rows     []string
	selStart int
	selEnd   int
	bottom   bool
	hints    []string
}

func newPane(title string) workspacePane {
	return workspacePane{title: title, selStart: -1, selEnd: -1}
}

func (p *workspacePane) mark(start int) {
	p.selStart, p.selEnd = start, len(p.rows)-1
}

// homeItem is a conversation entry on the home screen; reason marks what waits for the owner.
type homeItem struct {
	peer    string
	message engine.Message
	reason  string
}

func (w *workspace) waitingItems() []homeItem {
	now := time.Now()
	var items []homeItem
	for i := len(w.history) - 1; i >= 0; i-- {
		m := w.history[i]
		if reason := waitingReason(m, w.mailbox, now); reason != "" {
			items = append(items, homeItem{peer: messagePeer(m, w.mailbox), message: m, reason: reason})
		}
	}
	return items
}

func waitingReason(m engine.Message, mailbox string, now time.Time) string {
	incoming := m.To == mailbox
	switch {
	case incoming && m.Type == types.MessageRequest && m.RespondedAt == nil && m.ReceivedAt == nil:
		return "ждёт принятия"
	case incoming && m.Type == types.MessageRequest && m.RespondedAt == nil:
		return "ждёт итога"
	case incoming && m.Type == types.MessageResponse && m.AckAt == nil:
		return "ждёт ACK"
	case incoming:
		return ""
	case m.Type == types.MessageRequest && m.RespondedAt == nil && m.TimeoutAt != nil:
		if deadline, err := time.Parse(time.RFC3339Nano, *m.TimeoutAt); err == nil && !deadline.After(now) {
			return "просрочено"
		}
	}
	if m.DeliveryState != nil {
		switch *m.DeliveryState {
		case "unknown":
			return "доставка неизвестна"
		case "rejected":
			return "доставка отклонена"
		}
	}
	return ""
}

// homeEntries is the team feed on the owner's Home and one mailbox otherwise.
func (w *workspace) homeEntries() []homeItem {
	if w.teamView() {
		return w.teamItems()
	}
	return w.homeItems()
}

// waitingCount counts the leading entries that wait for an action.
func (w *workspace) waitingCount() int {
	if w.teamView() {
		return w.teamWaiting()
	}
	return len(w.waitingItems())
}

// homeItems lists waiting messages first, then the latest message of each other conversation.
func (w *workspace) homeItems() []homeItem {
	items := w.waitingItems()
	seen := make(map[string]bool)
	for _, item := range items {
		seen[item.message.ID] = true
	}
	peers := make(map[string]bool)
	recent := 0
	for i := len(w.history) - 1; i >= 0 && recent < 8; i-- {
		m := w.history[i]
		peer := messagePeer(m, w.mailbox)
		if peers[peer] {
			continue
		}
		peers[peer] = true
		if !seen[m.ID] {
			items = append(items, homeItem{peer: peer, message: m})
			recent++
		}
	}
	return items
}

func (v workspaceView) homePane(w *workspace) workspacePane {
	p := newPane("Arrow · " + w.mailbox)
	p.hints = []string{"Enter открыть", "/ команды", "? справка"}
	if w.teamView() {
		p.hints[0] = "Enter цепочка"
	}
	if w.identityHint != "" {
		p.rows = append(p.rows, v.paint(inkMuted, fitText(w.identityHint, v.width)))
	}
	if reason := w.attention(); reason != "" {
		p.rows = append(p.rows, v.paint(inkNotice, fitText(reason, v.width)), "")
	}
	if w.historyError != "" {
		p.rows = append(p.rows, flowText(w.historyError, v.width)...)
	}

	items := w.homeEntries()
	waiting := w.waitingCount()
	nameWidth := 18
	if w.teamView() {
		nameWidth = 30
	}
	selected := clampIndex(w.homeIndex, len(items))
	p.rows = append(p.rows, v.paint(inkTitle, "Ждут тебя"))
	if waiting == 0 {
		p.rows = append(p.rows, "  "+v.paint(inkMuted, "Ничего не ждёт ответа."))
	}
	for i, item := range items {
		if i == waiting {
			p.rows = append(p.rows, "", v.paint(inkTitle, "Недавно"))
		}
		meta, ink := item.reason, inkNotice
		if meta == "" {
			meta, ink = shortStamp(item.message.SentAt), inkMuted
		}
		p.rows = append(p.rows, v.itemRow(i == selected, item.peer, nameWidth, previewText(item.message.Text), meta, ink))
		if i == selected {
			p.mark(len(p.rows) - 1)
		}
	}
	if len(items) == 0 && w.historyError == "" {
		p.rows = append(p.rows, "", v.paint(inkMuted, "Переписки пока нет. Напишите / и имя агента."))
	}

	p.rows = append(p.rows, "", v.paint(inkTitle, "Что можно сделать"))
	for _, hint := range [][2]string{
		{"написать агенту", "/ и имя агента"},
		{"цепочка поручения", "Enter на сообщении"},
		{"статус и логи", "/ система"},
		{"все возможности", "/ справка или ?"},
	} {
		p.rows = append(p.rows, "  "+v.paint(inkMuted, padRight(hint[0], 20))+"  "+fitText(hint[1], v.width-24))
	}
	return p
}

func (v workspaceView) chatPane(w *workspace) workspacePane {
	p := newPane(w.mailbox + " ↔ " + w.peer)
	if !w.canAct() {
		p.title += " · только просмотр"
	}
	p.hints = []string{"Enter цепочка", "/ команды", "Esc назад"}
	if w.input != "" {
		p.hints = []string{"Enter отправить", "Ctrl-J строка", "Esc очистить"}
	}
	if count := waitingWith(w, w.peer); count > 0 {
		p.right, p.rightInk = fmt.Sprintf("%d ждёт ответа", count), inkNotice
	}
	if w.historyError != "" {
		p.rows = flowText(w.historyError, v.width)
		return p
	}

	rows := w.chatMessages()
	if len(rows) == 0 {
		p.rows = []string{v.paint(inkMuted, "Сообщений пока нет.")}
		return p
	}
	bubble := min(v.width-2, max(24, v.width*3/4))
	selected := clampIndex(w.chatIndex, len(rows))
	for i, m := range rows {
		mine := messageSender(m) == w.mailbox
		header := messageSender(m) + " · " + shortStamp(m.SentAt)
		if m.Type != types.MessageRequest {
			header += " · " + lowerFirst(messageKind(m))
		}
		status, ink := chatStatus(m)
		lines := []struct{ text, ink string }{{header, inkMuted}}
		for _, line := range flowText(textOrEmpty(m.Text), bubble) {
			lines = append(lines, struct{ text, ink string }{line, ""})
		}
		lines = append(lines, struct{ text, ink string }{status, ink})

		// The owner's messages sit on the right as one block with a shared left edge.
		pad := ""
		if mine {
			block := 0
			for _, line := range lines {
				block = max(block, textColumns(fitText(line.text, v.width-1)))
			}
			pad = strings.Repeat(" ", max(0, v.width-1-block))
		}
		start := len(p.rows)
		for _, line := range lines {
			marker := " "
			if i == selected {
				marker = v.paint(inkAccent, "▌")
			}
			text := fitText(line.text, v.width-1)
			if line.ink != "" {
				text = v.paint(line.ink, text)
			}
			p.rows = append(p.rows, marker+pad+text)
		}
		if i == selected {
			p.mark(start)
		}
		p.rows = append(p.rows, "")
	}
	p.bottom = true
	return p
}

func waitingWith(w *workspace, peer string) int {
	count := 0
	for _, item := range w.waitingItems() {
		if item.peer == peer {
			count++
		}
	}
	return count
}

func chatStatus(m engine.Message) (string, string) {
	label := lowerFirst(state(listRecord{Message: m}))
	if m.DeliveryState != nil && (*m.DeliveryState == "unknown" || *m.DeliveryState == "rejected") {
		return label + " · " + lowerFirst(messageDelivery(m)), inkError
	}
	switch {
	case strings.Contains(label, "ожидает"):
		return label, inkNotice
	case label == "ACK получен":
		return label, inkGood
	default:
		return label, inkMuted
	}
}

func (v workspaceView) chainPane(w *workspace) workspacePane {
	p := newPane("Цепочка поручения")
	p.hints = []string{"↑↓ узел", "/ команды", "Esc к переписке"}
	if w.chainError != "" {
		p.rows = flowText(w.chainError, v.width)
		return p
	}
	rows := chainRows(w.chain)
	if len(rows) == 0 {
		p.rows = []string{v.paint(inkMuted, "Цепочка пуста.")}
		return p
	}
	root := rows[0].message
	p.title = fitText(textOrEmpty(root.Text), v.width/2)
	p.right, p.rightInk = lowerFirst(state(listRecord{Message: root})), inkMuted

	prefixes := treePrefixes(rows)
	nameWidth := 0
	for i, row := range rows {
		nameWidth = max(nameWidth, textColumns(prefixes[i]+messageSender(row.message)+" → "+row.message.To))
	}
	nameWidth = min(nameWidth, v.width/2)
	selected := clampIndex(w.chainIndex, len(rows))
	for i, row := range rows {
		m := row.message
		meta, ink := chatStatus(m)
		if m.Type == types.MessageSteer {
			meta, ink = "реплика", inkMuted
		}
		name := prefixes[i] + messageSender(m) + " → " + m.To
		p.rows = append(p.rows, v.itemRow(i == selected, name, nameWidth, oneLine(m.Text), meta, ink))
		if i == selected {
			p.mark(len(p.rows) - 1)
		}
	}

	m := rows[selected].message
	p.rows = append(p.rows, "", v.section(messageKind(m)+" · "+messageSender(m)+" → "+m.To))
	p.rows = append(p.rows, flowText(textOrEmpty(m.Text), v.width)...)
	p.rows = append(p.rows, v.paint(inkMuted, fitText(messageTimeline(m), v.width)))
	return p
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

func messageTimeline(m engine.Message) string {
	parts := []string{"сохранено " + shortStamp(m.SentAt)}
	if delivery := messageDelivery(m); delivery != "Нет отметки" {
		parts = append(parts, lowerFirst(delivery))
	}
	if m.ReceivedAt != nil {
		parts = append(parts, "принято "+shortStamp(*m.ReceivedAt))
	}
	if m.RespondedAt != nil {
		parts = append(parts, "итог "+shortStamp(*m.RespondedAt))
	}
	if m.AckAt != nil {
		parts = append(parts, "ACK "+shortStamp(*m.AckAt))
	}
	if m.TimeoutAt != nil {
		parts = append(parts, "срок "+shortStamp(*m.TimeoutAt))
	}
	return strings.Join(parts, " · ")
}

func (v workspaceView) agentsPane(w *workspace) workspacePane {
	p := newPane("Агенты")
	p.hints = []string{"Enter открыть ящик", "/ команды", "Esc назад"}
	if len(w.agents) == 0 {
		p.rows = []string{v.paint(inkMuted, "Зарегистрированных агентов нет.")}
		return p
	}
	selected := clampIndex(w.agentIndex, len(w.agents))
	for i, agent := range w.agents {
		marks := []string{agent.Harness}
		switch {
		case agent.ID == w.self.ID:
			marks = append(marks, "моя сессия")
		case agent.ID == w.mailbox:
			marks = append(marks, "открыт")
		}
		meta := joinParts(marks...)
		p.rows = append(p.rows, v.itemRow(i == selected, agent.ID, 22, agent.Role, meta, inkMuted))
		if i == selected {
			p.mark(len(p.rows) - 1)
		}
	}
	agent := w.agents[selected]
	if agent.Description != "" || agent.CWD != nil {
		p.rows = append(p.rows, "", v.section(agent.ID))
		if agent.Description != "" {
			p.rows = append(p.rows, v.field("Описание", agent.Description)...)
		}
		if agent.CWD != nil {
			p.rows = append(p.rows, v.field("Папка", *agent.CWD)...)
		}
	}
	return p
}

func (v workspaceView) systemPane(w *workspace) workspacePane {
	s := w.system
	p := newPane("Система")
	p.hints = []string{"↑↓ логи", "/ команды", "Esc назад"}

	server := "API отвечает · " + localConnection()
	if w.directoryError != "" {
		server = "недоступен: " + w.directoryError
	}
	p.rows = append(p.rows, v.field("Сервер  ", server)...)
	if s.statusErr != "" {
		p.rows = append(p.rows, v.field("Сборка  ", s.statusErr)...)
	} else {
		build := localStamp(s.builtAt)
		if len(s.revision) >= 7 {
			build += " · " + s.revision[:7]
		}
		if s.dirty {
			build += " · с незафиксированными изменениями"
		}
		p.rows = append(p.rows, v.field("Сборка  ", build)...)
		cli := "не удалось сверить"
		if s.cliMatch != nil && *s.cliMatch {
			cli = "совпадает со сборкой"
		} else if s.cliMatch != nil {
			cli = "отличается от сборки · arrow update"
		}
		p.rows = append(p.rows, v.field("CLI     ", cli)...)
	}
	master := w.config["TELEGRAM_MASTER"]
	if master == "" {
		master = "не задан · / Telegram"
	}
	p.rows = append(p.rows, v.field("Мастер  ", masterAgentKey+" → "+master)...)
	telegramLine := "не подключён · / Telegram"
	if w.telegramConnected() {
		telegramLine = s.telegramState()
	}
	p.rows = append(p.rows, v.field("Telegram", telegramLine)...)

	title := fmt.Sprintf("Просрочки · %d", len(s.timeouts))
	p.rows = append(p.rows, "", v.section(title))
	switch {
	case s.timeoutsErr != "":
		p.rows = append(p.rows, v.paint(inkError, fitText(s.timeoutsErr, v.width)))
	case len(s.timeouts) == 0:
		p.rows = append(p.rows, v.paint(inkMuted, "Просроченных поручений нет."))
	}
	for i, m := range s.timeouts {
		if i == 3 {
			p.rows = append(p.rows, v.paint(inkMuted, fmt.Sprintf("и ещё %d", len(s.timeouts)-3)))
			break
		}
		deadline := ""
		if m.TimeoutAt != nil {
			deadline = "срок " + shortStamp(*m.TimeoutAt)
		}
		p.rows = append(p.rows, v.itemRow(false, messageSender(m)+" → "+m.To, 26, oneLine(m.Text), deadline, inkNotice))
	}

	title = "Логи"
	if s.errorsOnly {
		title += " · только ошибки"
	}
	p.rows = append(p.rows, "", v.section(title))
	if s.logErr != "" {
		p.rows = append(p.rows, v.paint(inkError, fitText(s.logErr, v.width)))
		return p
	}
	var logs []string
	for _, line := range s.logs {
		if s.errorsOnly && line.level != "ERROR" && line.level != "WARN" {
			continue
		}
		logs = append(logs, v.logRow(line))
	}
	// Room for the journal is what the status block leaves; scroll counts from the newest line.
	room := max(3, v.height-len(p.rows))
	w.scroll = min(w.scroll, max(0, len(logs)-room))
	end := len(logs) - w.scroll
	p.rows = append(p.rows, logs[max(0, end-room):end]...)
	if len(logs) == 0 {
		p.rows = append(p.rows, v.paint(inkMuted, "Записей нет."))
	}
	return p
}

func (v workspaceView) logRow(line logLine) string {
	if line.stamp == "" && line.level == "" {
		return fitText(line.text, v.width)
	}
	level := strings.ToLower(line.level)
	ink := inkMuted
	switch line.level {
	case "ERROR":
		ink = inkError
	case "WARN":
		ink = inkNotice
	}
	text := fitText(line.text, max(0, v.width-16))
	if line.level == "ERROR" {
		text = v.paint(inkError, text)
	}
	return v.paint(inkMuted, padRight(line.stamp, 8)) + " " + v.paint(ink, padRight(level, 6)) + " " + text
}

func (v workspaceView) helpPane() workspacePane {
	p := newPane("Arrow · справка")
	p.hints = []string{"↑↓ прокрутка", "Esc назад"}
	p.rows = append(p.rows, flowText("Arrow передаёт поручения между агентами и показывает, что с ними стало.", v.width)...)
	p.rows = append(p.rows, "")
	for _, row := range [][2]string{
		{"Переписка", "написать агенту, ответить, подтвердить итог"},
		{"Цепочка", "от исходного запроса до последнего ответа"},
		{"Агенты", "кто зарегистрирован, чей ящик открыть"},
		{"Система", "работает ли сервер, логи, просрочки"},
		{"Telegram", "подключить бота, чтобы писать мастеру с телефона"},
	} {
		p.rows = append(p.rows, v.paint(inkAccent, padRight(row[0], 11))+" "+fitText(row[1], v.width-12))
	}
	p.rows = append(p.rows, "", v.paint(inkTitle, "Клавиши"))
	for _, row := range [][2]string{
		{"/", "найти агента или действие"},
		{"Enter", "открыть или выполнить"},
		{"Esc", "назад или очистить ввод"},
		{"↑↓", "выбор"},
		{"Ctrl-J", "новая строка в сообщении"},
		{"Ctrl-C", "выход"},
	} {
		p.rows = append(p.rows, padRight(row[0], 8)+" "+fitText(row[1], v.width-9))
	}
	p.rows = append(p.rows, "")
	p.rows = append(p.rows, flowText("В переписке текст без / уходит поручением открытому собеседнику. На других экранах ввод сразу ищет команды.", v.width)...)
	p.rows = append(p.rows, "", v.paint(inkMuted, fitText("Команды для агентов: arrow cli --help", v.width)))
	return p
}

func (v workspaceView) palettePane(w *workspace, base workspacePane) workspacePane {
	p := newPane(base.title)
	p.right, p.rightInk = base.right, base.rightInk
	p.hints = []string{"↑↓ выбрать", "Enter выполнить", "Esc закрыть"}
	entries := w.filteredPalette()
	if len(entries) == 0 {
		p.rows = []string{v.paint(inkMuted, "Ничего не найдено. Попробуйте «справка».")}
		return p
	}
	w.paletteIndex = clampIndex(w.paletteIndex, len(entries))
	grouped := w.paletteQuery() == ""
	group := ""
	for i, entry := range entries {
		if grouped && entry.group != group {
			if group != "" {
				p.rows = append(p.rows, "")
			}
			group = entry.group
			p.rows = append(p.rows, v.paint(inkMuted, entry.group))
		}
		p.rows = append(p.rows, v.itemRow(i == w.paletteIndex, entry.label, 22, entry.hint, "", ""))
		if i == w.paletteIndex {
			p.mark(len(p.rows) - 1)
		}
	}
	return p
}

// itemRow aligns a name column, a text column and a right meta column.
func (v workspaceView) itemRow(selected bool, name string, nameWidth int, text, meta, metaInk string) string {
	inner := v.width - 2
	nameWidth = min(nameWidth, inner)
	meta = fitText(meta, inner/2)
	metaWidth := textColumns(meta)
	textWidth := inner - nameWidth - 2
	if metaWidth > 0 {
		textWidth -= metaWidth + 2
	}
	head := padRight(fitText(name, nameWidth), nameWidth)
	if textWidth >= 8 {
		head += "  " + padRight(fitText(text, textWidth), textWidth)
	}
	head = padRight(head, inner-metaWidth)
	if selected {
		return v.paint(inkSelection, "› "+head+meta)
	}
	if metaInk != "" {
		meta = v.paint(metaInk, meta)
	}
	return "  " + head + meta
}

func (v workspaceView) field(label, value string) []string {
	if value == "" {
		value = "—"
	}
	prefix := label + "  "
	if v.width < textColumns(prefix)+12 {
		return append([]string{v.paint(inkMuted, fitText(label, v.width))}, flowText(value, v.width)...)
	}
	rows := flowText(value, v.width-textColumns(prefix))
	rows[0] = v.paint(inkMuted, prefix) + rows[0]
	for i := 1; i < len(rows); i++ {
		rows[i] = strings.Repeat(" ", textColumns(prefix)) + rows[i]
	}
	return rows
}

// joinParts joins the non-empty parts with a middle dot.
func joinParts(parts ...string) string {
	var kept []string
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}

// lowerFirst lowercases only the first letter, keeping terms such as ACK.
func lowerFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError || (size < len(s) && unicode.IsUpper([]rune(s[size:])[0])) {
		return s
	}
	return string(unicode.ToLower(r)) + s[size:]
}

func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-textColumns(s)))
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

func messageDelivery(m engine.Message) string {
	value := m.DeliveryState
	if value == nil {
		value = m.SteerState
	}
	if value == nil {
		return "Нет отметки"
	}
	switch *value {
	case "pending":
		return "Ожидает отправки"
	case "queued":
		return "Передано транспорту"
	case "applied":
		return "Применено"
	case "unknown":
		return "Исход доставки неизвестен"
	case "rejected":
		return "Доставка отклонена"
	default:
		return oneLine(*value)
	}
}

func messageKind(m engine.Message) string {
	switch m.Type {
	case types.MessageRequest:
		return "Поручение"
	case types.MessageResponse:
		return "Итог"
	case types.MessageSteer:
		return "Реплика"
	default:
		return string(m.Type)
	}
}

func (v workspaceView) formPane(w *workspace) workspacePane {
	form := w.form
	p := newPane(form.title)
	p.hints = []string{"Tab поле", "Ctrl-S сохранить", "Esc отменить"}
	if form.parentID != "" {
		p.rows = append(p.rows, v.field("Источник", form.parentID)...)
	}
	if form.replyTo != "" {
		p.rows = append(p.rows, v.field("Ответ на", form.replyTo)...)
	}
	if form.kind == 'e' {
		p.rows = append(p.rows, v.field(w.session.harness, w.session.id)...)
	}
	for i, field := range form.fields {
		label := "  " + field.label
		value := field.value
		if i == form.index {
			label = "› " + field.label
			value += "▏"
			if field.multiline {
				p.hints = []string{"Ctrl-J строка", "Ctrl-S сохранить", "Esc отменить"}
			}
		}
		start := len(p.rows)
		p.rows = append(p.rows, v.paint(inkTitle, fitText(label, v.width)))
		p.rows = append(p.rows, flowText(value, v.width)...)
		if i == form.index {
			p.mark(start)
		}
	}
	if form.kind == 's' {
		p.rows = append(p.rows, v.paint(inkMuted, fmt.Sprintf("%d / 256", len([]rune(form.fields[len(form.fields)-1].value)))))
	}
	return p
}
