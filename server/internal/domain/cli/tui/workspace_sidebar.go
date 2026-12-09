package tui

import (
	"bufio"
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

const maxWorkspaceInput = engine.MaxRequestBody

// workspaceEvent is one key, control sequence or bracketed paste from the terminal.
type workspaceEvent struct {
	key      rune
	sequence string
	paste    string
	isPaste  bool
	pasteOK  bool
	err      error
}

func readWorkspaceInput(reader *bufio.Reader, events chan<- workspaceEvent, done <-chan struct{}) {
	send := func(event workspaceEvent) bool {
		select {
		case events <- event:
			return true
		case <-done:
			return false
		}
	}
	for {
		key, _, err := reader.ReadRune()
		if err != nil {
			send(workspaceEvent{err: err})
			return
		}
		event := workspaceEvent{key: key}
		if key == 27 && reader.Buffered() > 0 {
			if first, _ := reader.Peek(1); first[0] == '[' {
				reader.Discard(1)
				event = workspaceEvent{sequence: readControlSequence(reader)}
				if event.sequence == "200~" {
					text, ok := workspacePaste(reader)
					event = workspaceEvent{paste: text, isPaste: true, pasteOK: ok}
				}
			}
		}
		if !send(event) {
			return
		}
	}
}

func readControlSequence(reader *bufio.Reader) string {
	var sequence strings.Builder
	for sequence.Len() < 48 {
		b, err := reader.ReadByte()
		if err != nil {
			return ""
		}
		sequence.WriteByte(b)
		if b >= 0x40 && b <= 0x7e {
			return sequence.String()
		}
	}
	return ""
}

func workspacePaste(reader *bufio.Reader) (string, bool) {
	const end = "\x1b[201~"
	var data []byte
	matched := 0
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return "", false
		}
		if len(data) < engine.MaxRequestBody+len(end)+1 {
			data = append(data, b)
		}
		if b == end[matched] {
			matched++
			if matched == len(end) {
				if len(data) > engine.MaxRequestBody+len(end) {
					return "", false
				}
				text := strings.ReplaceAll(string(data[:len(data)-len(end)]), "\r\n", "\n")
				return terminal.Clean(strings.ReplaceAll(text, "\r", "\n")), true
			}
		} else if b == end[0] {
			matched = 1
		} else {
			matched = 0
		}
	}
}

// Letter keys also work in the Russian layout: the same physical key gives т, р, у, й.
var workspaceKeys = map[rune]rune{'т': 'n', 'р': 'h', 'у': 'e', 'й': 'q', 'Т': 'n', 'Р': 'h', 'У': 'e', 'Й': 'q'}

// handle applies one event and reports whether the window should close.
func (w *workspace) handle(ctx context.Context, event workspaceEvent) bool {
	switch {
	case event.isPaste:
		if !event.pasteOK {
			w.notice = "The pasted text is too long or was cut off."
			return false
		}
		w.insertText(event.paste)
		return false
	case event.sequence != "":
		w.control(ctx, event.sequence)
		return false
	}

	key := event.key
	if key == 3 {
		return true
	}
	switch {
	case w.onboard != nil:
		w.onboardingKey(ctx, key)
		return false
	case w.form != nil:
		w.editForm(ctx, key)
		return false
	case w.tokenInput():
		w.tokenKey(ctx, key)
		return false
	}

	w.notice = ""
	if mapped, ok := workspaceKeys[key]; ok {
		key = mapped
	}
	switch key {
	case 27:
		w.back(ctx)
	case '\r', '\n':
		w.enter(ctx)
	case '\t':
		w.toggle()
	case 'n':
		w.openForm('n')
	case 'e':
		if w.tab == tabAgents {
			w.openForm('a')
		}
	case 'h', '?':
		w.openTab(ctx, tabSettings)
		w.settingsTab.section = sectionHelp
	case 'q':
		return true
	}
	return false
}

func (w *workspace) onboardingKey(ctx context.Context, key rune) {
	switch key {
	case '\r', '\n':
		w.onboardingNext(ctx)
	case 27:
		w.onboardingLater(ctx)
	}
}

// tokenKey edits the hidden bot token on the Telegram step.
func (w *workspace) tokenKey(ctx context.Context, key rune) {
	switch key {
	case 27:
		w.back(ctx)
	case '\r', '\n':
		w.telegramSubmit(ctx)
	case 127, 8:
		_, size := utf8.DecodeLastRuneInString(w.input)
		w.input = w.input[:len(w.input)-size]
	case 21:
		w.input = ""
	default:
		if unicode.IsPrint(key) {
			w.insertText(string(key))
		}
	}
}

// insertText fills the form field in focus or the bot token; elsewhere typing does nothing.
func (w *workspace) insertText(text string) {
	switch {
	case w.form != nil:
		w.form.fields[w.form.index].insert(text)
	case w.tokenInput():
		text = strings.TrimSpace(terminal.OneLine(text))
		if len(w.input)+len(text) <= maxWorkspaceInput {
			w.input += text
		}
	}
}

// enter runs the one main action the footer names for the current place.
func (w *workspace) enter(ctx context.Context) {
	switch w.tab {
	case tabHome:
		items := w.waitingItems()
		if len(items) > 0 {
			w.openRequest(ctx, items[clampIndex(w.homeTab.index, len(items))].message)
		}
	case tabRequests:
		if !w.requestsTab.chainFocus {
			if len(w.requestRoots()) > 0 {
				w.requestsTab.chainFocus, w.requestsTab.chainIndex = true, 0
			}
			return
		}
		switch w.mainAction() {
		case "take":
			w.markMessage(ctx, "take")
		case "reply":
			w.openForm('y')
		case "acknowledge":
			w.markMessage(ctx, "ack")
		}
	case tabAgents:
		if !w.agentsTab.mailFocus {
			if len(w.agents) > 0 {
				w.agentsTab.mailFocus, w.agentsTab.mailIndex = true, 0
			}
			return
		}
		mail := w.agentMail()
		if len(mail) > 0 {
			w.openRequest(ctx, mail[clampIndex(w.agentsTab.mailIndex, len(mail))])
		}
	case tabSettings:
		if w.narrow && !w.settingsTab.focus && !w.telegram.busy() {
			w.settingsTab.focus = true
			return
		}
		switch w.settingsTab.section {
		case sectionServer:
			w.restartFromSettings(ctx)
		case sectionTelegram:
			w.telegramSubmit(ctx)
		case sectionLogs:
			w.settingsTab.focus = true
		case sectionTimeouts:
			if !w.settingsTab.focus {
				w.settingsTab.focus = len(w.system.timeouts) > 0
				return
			}
			w.closeOverdue(ctx)
		}
	}
}

// toggle switches incoming and outgoing mail, or the journal's error filter.
func (w *workspace) toggle() {
	switch {
	case w.tab == tabAgents:
		w.agentsTab.mailOut = !w.agentsTab.mailOut
		w.agentsTab.mailIndex, w.agentsTab.mailTop = 0, 0
	case w.tab == tabSettings && w.settingsTab.section == sectionLogs:
		w.system.errorsOnly = !w.system.errorsOnly
		w.settingsTab.scroll = 0
	}
}

func (w *workspace) control(ctx context.Context, sequence string) {
	if w.form != nil {
		switch sequence {
		case "A":
			w.form.index = (w.form.index + len(w.form.fields) - 1) % len(w.form.fields)
		case "B":
			w.form.index = (w.form.index + 1) % len(w.form.fields)
		}
		return
	}
	if w.onboard != nil {
		return
	}
	switch sequence {
	case "A":
		w.move(-1)
	case "B":
		w.move(1)
	case "C":
		w.switchTab(ctx, 1)
	case "D":
		w.switchTab(ctx, -1)
	case "5~":
		w.move(-max(1, w.bodyPage/2))
	case "6~":
		w.move(max(1, w.bodyPage/2))
	default:
		w.mouse(sequence)
	}
}

// mouse handles only the wheel; selection stays on the keyboard path.
func (w *workspace) mouse(sequence string) {
	if !strings.HasPrefix(sequence, "<") || !strings.HasSuffix(sequence, "M") {
		return
	}
	parts := strings.Split(sequence[1:len(sequence)-1], ";")
	if len(parts) != 3 {
		return
	}
	switch button, err := strconv.Atoi(parts[0]); {
	case err != nil:
	case button == 64:
		w.move(-1)
	case button == 65:
		w.move(1)
	}
}
