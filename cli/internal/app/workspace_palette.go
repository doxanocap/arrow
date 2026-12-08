package app

import (
	"context"
	"slices"
	"strings"
)

const (
	groupGo      = "Перейти"
	groupMessage = "Для выбранного сообщения"
	groupAction  = "Действия"
	groupHelp    = "Справка"
)

// paletteEntry is one destination or action. Entries exist only while they are available.
type paletteEntry struct {
	group string
	label string
	hint  string
	run   func(context.Context)
	// searchOnly entries appear once the user types, keeping the first list short.
	searchOnly bool
}

const palettePeers = 5

func (w *workspace) paletteEntries() []paletteEntry {
	var entries []paletteEntry
	add := func(group, label, hint string, run func(context.Context)) {
		entries = append(entries, paletteEntry{group: group, label: label, hint: hint, run: run})
	}

	for i, peer := range w.peers() {
		hint := "переписка"
		if role := w.agentRole(peer); role != "" {
			hint += " · " + role
		}
		add(groupGo, peer, hint, func(context.Context) { w.openChat(peer, "") })
		entries[len(entries)-1].searchOnly = i >= palettePeers
	}
	if w.screen != screenHome {
		add(groupGo, "Главная", "что ждёт ответа", func(ctx context.Context) { w.open(ctx, screenHome) })
	}
	add(groupGo, "Агенты", "кто есть в системе, чей ящик открыть", func(ctx context.Context) { w.open(ctx, screenAgents) })
	add(groupGo, "Система", "статус, логи, просрочки", func(ctx context.Context) { w.open(ctx, screenSystem) })

	if m, ok := w.selectedMessage(); ok {
		if w.screen == screenChat && m.RequestID != nil {
			add(groupMessage, "Цепочка", "всё поручение деревом", func(ctx context.Context) { w.openChain(ctx, m) })
		}
		if w.isIncoming(m) {
			switch {
			case canTake(m):
				add(groupMessage, "Принять", "взять поручение в работу", func(ctx context.Context) { w.markMessage(ctx, "take") })
			case w.canReply(m):
				add(groupMessage, "Ответить", "итог автору поручения", func(context.Context) { w.openForm('y') })
			case canAck(m):
				add(groupMessage, "Подтвердить", "ACK: итог получен", func(ctx context.Context) { w.markMessage(ctx, "ack") })
			}
			add(groupMessage, "Реплика", "короткое уточнение по сообщению", func(context.Context) { w.openForm('s') })
			add(groupMessage, "Делегировать", "передать дальше с привязкой", func(context.Context) { w.openForm('g') })
		}
	}

	if w.canAct() {
		add(groupAction, "Новое поручение", "одному или нескольким агентам", func(context.Context) { w.openForm('n') })
		if w.screen == screenChat {
			add(groupAction, "Реплика "+w.peer, "короткое сообщение вне очереди", func(context.Context) { w.openForm('s') })
		}
	}
	if w.screen == screenSystem {
		label := "Только ошибки"
		if w.system.errorsOnly {
			label = "Все записи лога"
		}
		add(groupAction, label, "фильтр логов", func(context.Context) { w.system.errorsOnly = !w.system.errorsOnly; w.scroll = 0 })
	}
	add(groupAction, "Telegram", "подключить бота к мастеру", func(ctx context.Context) { w.openTelegram(ctx) })
	if w.session.id != "" && w.session.harness != ownerHarness {
		add(groupAction, "Моя регистрация", "адрес и роль этой сессии", func(context.Context) { w.openForm('e') })
	}
	add(groupAction, "Регистрация по ID", "сессия Codex или Claude", func(context.Context) { w.openForm('E') })
	add(groupAction, "Обновить", "перечитать данные сервера", func(ctx context.Context) { w.refresh(ctx) })
	add(groupHelp, "Что умеет Arrow", "возможности и клавиши", func(ctx context.Context) { w.open(ctx, screenHelp) })
	add(groupHelp, "Выход", "закрыть окно, также Ctrl-C", func(context.Context) { w.quit = true })

	return entries
}

// filteredPalette ranks label prefixes, then substrings, then letters in order.
func (w *workspace) filteredPalette() []paletteEntry {
	entries := w.paletteEntries()
	query := strings.ToLower(w.paletteQuery())
	if query == "" {
		return slices.DeleteFunc(entries, func(entry paletteEntry) bool { return entry.searchOnly })
	}
	type ranked struct {
		entry paletteEntry
		score int
	}
	var rows []ranked
	for _, entry := range entries {
		label := strings.ToLower(entry.label)
		text := label + " " + strings.ToLower(entry.hint+" "+entry.group)
		switch {
		case strings.HasPrefix(label, query):
			rows = append(rows, ranked{entry, 0})
		case strings.Contains(text, query):
			rows = append(rows, ranked{entry, 1})
		case subsequence(label, query):
			rows = append(rows, ranked{entry, 2})
		}
	}
	slices.SortStableFunc(rows, func(a, b ranked) int { return a.score - b.score })
	result := make([]paletteEntry, len(rows))
	for i, row := range rows {
		result[i] = row.entry
	}
	return result
}

func subsequence(text, query string) bool {
	rest := []rune(query)
	for _, r := range text {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return len(rest) == 0
}

// peers lists recent conversations first, then every other registered agent.
func (w *workspace) peers() []string {
	seen := map[string]bool{w.mailbox: true, "": true}
	var peers []string
	for i := len(w.history) - 1; i >= 0; i-- {
		peer := messagePeer(w.history[i], w.mailbox)
		if !seen[peer] {
			seen[peer] = true
			peers = append(peers, peer)
		}
	}
	for _, agent := range w.agents {
		if !seen[agent.ID] {
			seen[agent.ID] = true
			peers = append(peers, agent.ID)
		}
	}
	return peers
}

func (w *workspace) agentRole(key string) string {
	for _, agent := range w.agents {
		if agent.ID == key {
			return agent.Role
		}
	}
	return ""
}
