package app

import (
	"bufio"
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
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
				return cleanTerminal(strings.ReplaceAll(text, "\r", "\n")), true
			}
		} else if b == end[0] {
			matched = 1
		} else {
			matched = 0
		}
	}
}

// handle applies one event and reports whether the window should close.
func (w *workspace) handle(ctx context.Context, event workspaceEvent) bool {
	switch {
	case event.isPaste:
		if !event.pasteOK {
			w.notice = "Вставка слишком длинная или прервана."
			return false
		}
		w.insertText(event.paste)
		return false
	case event.sequence != "":
		w.control(event.sequence)
		return false
	}

	key := event.key
	if key == 3 {
		return true
	}
	if w.form != nil {
		w.editForm(ctx, key)
		return false
	}
	w.notice = ""
	switch key {
	case 27:
		if w.input != "" {
			w.input, w.paletteIndex = "", 0
		} else {
			w.back(ctx)
		}
	case '\r':
		w.submit(ctx)
	case '\n':
		if w.input != "" && !w.paletteOpen() {
			w.insertText("\n")
		} else {
			w.submit(ctx)
		}
	case '\t':
		if w.paletteOpen() {
			w.paletteIndex++
		}
	case 127, 8:
		_, size := utf8.DecodeLastRuneInString(w.input)
		w.input = w.input[:len(w.input)-size]
		w.paletteIndex = 0
	case 21:
		w.input, w.paletteIndex = "", 0
	case '?':
		if w.input == "" && w.screen != screenChat && !w.tokenInput() {
			w.open(ctx, screenHelp)
			return false
		}
		w.insertText(string(key))
	default:
		if unicode.IsPrint(key) {
			w.insertText(string(key))
		}
	}
	return w.quit
}

func (w *workspace) insertText(text string) {
	if w.form != nil {
		w.form.fields[w.form.index].insert(text)
		return
	}
	if !strings.HasPrefix(w.input+text, "/") && w.screen != screenChat {
		text = oneLine(text)
	}
	if len(w.input)+len(text) <= maxWorkspaceInput {
		w.input += text
		w.paletteIndex = 0
	}
}

// paletteOpen reports whether typed text searches commands instead of composing a message.
func (w *workspace) paletteOpen() bool {
	return strings.HasPrefix(w.input, "/") || (w.input != "" && w.screen != screenChat && !w.tokenInput())
}

func (w *workspace) paletteQuery() string {
	return strings.TrimSpace(strings.TrimPrefix(w.input, "/"))
}

func (w *workspace) submit(ctx context.Context) {
	switch {
	case w.tokenInput() || (w.screen == screenTelegram && w.input == ""):
		w.telegramSubmit(ctx)
	case w.paletteOpen():
		entries := w.filteredPalette()
		if len(entries) == 0 {
			w.notice = "Ничего не найдено. / справка покажет возможности."
			return
		}
		entry := entries[clampIndex(w.paletteIndex, len(entries))]
		w.input, w.paletteIndex = "", 0
		entry.run(ctx)
	case w.input != "":
		w.sendInput(ctx)
	default:
		w.openSelection(ctx)
	}
}

func (w *workspace) openSelection(ctx context.Context) {
	switch w.screen {
	case screenHome:
		items := w.homeEntries()
		if len(items) == 0 {
			break
		}
		item := items[clampIndex(w.homeIndex, len(items))]
		if w.teamView() {
			w.openChain(ctx, item.message)
		} else {
			w.openChat(item.peer, item.message.ID)
		}
	case screenChat:
		if m, ok := w.selectedMessage(); ok {
			w.openChain(ctx, m)
		}
	case screenAgents:
		if len(w.agents) > 0 {
			w.openMailbox(ctx, w.agents[clampIndex(w.agentIndex, len(w.agents))].ID)
		}
	}
}

func (w *workspace) control(sequence string) {
	if w.form != nil {
		switch sequence {
		case "A":
			w.form.index = (w.form.index + len(w.form.fields) - 1) % len(w.form.fields)
		case "B":
			w.form.index = (w.form.index + 1) % len(w.form.fields)
		}
		return
	}
	switch sequence {
	case "A":
		w.move(-1)
	case "B":
		w.move(1)
	case "5~":
		w.move(-max(1, w.bodyPage/2))
	case "6~":
		w.move(max(1, w.bodyPage/2))
	case "Z":
		if w.paletteOpen() {
			w.paletteIndex--
		}
	default:
		w.mouse(sequence)
	}
}

func (w *workspace) move(delta int) {
	if w.paletteOpen() {
		w.paletteIndex = clampIndex(w.paletteIndex+delta, len(w.filteredPalette()))
		return
	}
	w.navigate(delta)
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
