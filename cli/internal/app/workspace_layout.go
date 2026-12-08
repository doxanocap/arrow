package app

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The view receives terminal columns, and adds styling only after fitting text.
// Data from the API never enters an escape sequence.
type workspaceView struct {
	width  int
	height int
	color  bool
}

// Accent and selection follow the Arrow palette: petal #C8F05C on violet #472F7F.
const (
	inkTitle     = "1"
	inkMuted     = "2"
	inkAccent    = "1;38;5;191"
	inkSelection = "1;97;48;5;54"
	inkNotice    = "33"
	inkGood      = "32"
	inkError     = "31"
)

func (v workspaceView) paint(style, text string) string {
	if !v.color {
		return text
	}
	return "\x1b[" + style + "m" + text + "\x1b[0m"
}

func columns(r rune) int {
	switch {
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), r == '\u200d':
		return 0
	case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana),
		r >= 0xff01 && r <= 0xff60, r >= 0x1f300 && r <= 0x1faff:
		return 2
	default:
		return 1
	}
}

func textColumns(s string) int {
	n := 0
	for _, r := range s {
		n += columns(r)
	}
	return n
}

func fitText(s string, width int) string {
	s = oneLine(s)
	if width <= 0 {
		return ""
	}
	if textColumns(s) <= width {
		return s
	}
	n := 0
	for i, r := range s {
		n += columns(r)
		if n > width-1 {
			return s[:i] + "…"
		}
	}
	return s
}

func flowText(s string, width int) []string {
	width = max(2, width)
	var lines []string
	for _, line := range strings.Split(cleanTerminal(s), "\n") {
		for {
			cells, split, cut := 0, 0, len(line)
			for i, r := range line {
				cells += columns(r)
				if cells > width {
					cut = i
					break
				}
				switch r {
				case ' ':
					split = i
				case '/':
					split = i + 1
				}
			}
			if cut == len(line) {
				lines = append(lines, line)
				break
			}
			if split > 0 {
				cut = split
			}
			lines = append(lines, line[:cut])
			line = strings.TrimLeft(line[cut:], " ")
		}
	}
	return lines
}

func (v workspaceView) rule() string { return v.paint(inkMuted, strings.Repeat("─", v.width)) }
func (v workspaceView) section(title string) string {
	title = fitText(title, v.width-3)
	return v.paint(inkTitle, title) + " " + v.paint(inkMuted, strings.Repeat("─", max(0, v.width-textColumns(title)-1)))
}

func (w *workspace) pane(v workspaceView) workspacePane {
	var p workspacePane
	switch w.screen {
	case screenChat:
		p = v.chatPane(w)
	case screenChain:
		p = v.chainPane(w)
	case screenAgents:
		p = v.agentsPane(w)
	case screenSystem:
		p = v.systemPane(w)
	case screenHelp:
		p = v.helpPane()
	case screenTelegram:
		p = v.telegramPane(w)
	default:
		p = v.homePane(w)
	}
	if w.directoryError != "" && w.screen != screenSystem && w.screen != screenHelp {
		p.rows = append([]string{v.paint(inkError, fitText("Сервер недоступен: "+w.directoryError, v.width)), ""}, p.rows...)
		p.selStart, p.selEnd = p.selStart+2, p.selEnd+2
		if p.selStart < 2 {
			p.selStart, p.selEnd = -1, -1
		}
	}
	switch {
	case w.form != nil:
		p = v.formPane(w)
	case w.paletteOpen():
		p = v.palettePane(w, p)
	}
	return p
}

// draw renders a header, the screen body, a notice, the input line and at most three hints.
func (w *workspace) draw(out io.Writer, width, height int) {
	_, noColor := os.LookupEnv("NO_COLOR")
	view := workspaceView{width: max(4, width-2), color: !noColor && os.Getenv("TERM") != "dumb"}
	// Header, rule, rule, input and hints; a short terminal keeps header, input and hints.
	compact := height < 10
	chrome := 5
	if compact {
		chrome = 3
	}
	if w.notice != "" {
		chrome++
	}
	room := max(1, height-chrome)
	view.height = room
	w.bodyPage = room

	p := w.pane(view)
	header := w.header(view, p)
	body := w.visibleRows(p, room)

	lines := []string{header}
	if !compact {
		lines = append(lines, view.rule())
	}
	for i := 0; i < room; i++ {
		row := ""
		if i < len(body) {
			row = body[i]
		}
		lines = append(lines, row)
	}
	if w.notice != "" {
		lines = append(lines, view.paint(inkNotice, fitText(w.notice, view.width)))
	}
	if !compact {
		lines = append(lines, view.rule())
	}
	lines = append(lines, w.inputLine(view), view.hints(p.hints))
	lines = lines[:min(len(lines), height)]

	fmt.Fprint(out, "\x1b[H "+strings.Join(lines, "\x1b[K\r\n ")+"\x1b[K\x1b[J")
}

func (w *workspace) header(v workspaceView, p workspacePane) string {
	right, ink := "● сервер работает", inkGood
	switch {
	case w.directoryError != "":
		right, ink = "● сервер недоступен", inkError
	case p.right != "":
		right, ink = p.right, p.rightInk
	default:
		if count := w.waitingCount(); count > 0 {
			right, ink = fmt.Sprintf("%d ждут ответа", count), inkNotice
		}
	}
	right = fitText(right, v.width/2)
	title := fitText(p.title, v.width-textColumns(right)-2)
	gap := strings.Repeat(" ", max(1, v.width-textColumns(title)-textColumns(right)))
	return v.paint(inkTitle, title) + gap + v.paint(ink, right)
}

// visibleRows keeps the selected range in view; a chat without a selection shows its end.
func (w *workspace) visibleRows(p workspacePane, room int) []string {
	if len(p.rows) <= room {
		w.listTop = 0
		return p.rows
	}
	top := w.listTop
	switch {
	case p.selStart >= 0:
		top = min(top, p.selStart)
		top = max(top, p.selEnd-room+1)
		if p.selEnd-p.selStart+1 > room {
			top = p.selStart
		}
	case p.bottom:
		top = len(p.rows) - room
	default:
		top = min(w.scroll, len(p.rows)-room)
		w.scroll = top
	}
	top = max(0, min(top, len(p.rows)-room))
	w.listTop = top
	return p.rows[top : top+room]
}

func (w *workspace) inputLine(v workspaceView) string {
	if w.form != nil {
		return v.paint(inkMuted, fitText("Форма открыта: заполните поля выше", v.width))
	}
	prompt := v.paint(inkAccent, "› ")
	if w.input == "" {
		placeholder := "Напишите / чтобы найти агента или действие"
		if w.tokenInput() {
			placeholder = "Вставьте токен бота"
		}
		if w.screen == screenChat {
			placeholder = "Только просмотр · / для команд"
			if w.canAct() {
				placeholder = "Написать " + w.peer + " или / для команд"
			}
		}
		return prompt + v.paint(inkMuted, fitText(placeholder, v.width-2)) + "▏"
	}
	text := strings.ReplaceAll(cleanTerminal(w.input), "\n", " ↵ ")
	if w.tokenInput() {
		text = strings.Repeat("•", min(utf8.RuneCountInString(w.input), 24))
	}
	return prompt + fitTail(text, v.width-3) + "▏"
}

func (v workspaceView) hints(hints []string) string {
	return "  " + v.paint(inkMuted, fitText(strings.Join(hints[:min(3, len(hints))], " · "), v.width-2))
}

// fitTail keeps the end of the text, where the cursor is.
func fitTail(s string, width int) string {
	if textColumns(s) <= width {
		return s
	}
	runes := []rune(s)
	n := 1
	for i := len(runes) - 1; i >= 0; i-- {
		n += columns(runes[i])
		if n > width {
			return "…" + string(runes[i+1:])
		}
	}
	return s
}
