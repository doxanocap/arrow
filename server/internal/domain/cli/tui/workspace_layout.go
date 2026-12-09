package tui

import (
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// The view receives terminal columns, and adds styling only after fitting text.
// Data from the API never enters an escape sequence.
type workspaceView struct {
	width  int
	height int
	color  bool
}

// The Volt theme of the Arrow design: blue #304BFF acts, volt #D7FF3F marks
// where the owner is. 256-colour codes keep the theme in every terminal.
const (
	inkTitle     = "1"
	inkMuted     = "2"
	inkAccent    = "1;38;5;191"
	inkAction    = "1;38;5;191"
	inkTab       = "1;38;5;16;48;5;191"
	inkSelection = "1;97;48;5;27"
	inkDim       = "38;5;245"
	inkWaiting   = "38;5;221"
	inkWorking   = "38;5;111"
	inkDone      = "38;5;121"
	inkNotice    = "38;5;221"
	inkGood      = "38;5;121"
	inkError     = "38;5;203"
)

// agentInks give every agent a stable colour; the owner is always volt.
var agentInks = []string{"38;5;111", "38;5;121", "38;5;221", "38;5;141", "38;5;81", "38;5;216"}

func (v workspaceView) paint(style, text string) string {
	if !v.color || style == "" {
		return text
	}
	return "\x1b[" + style + "m" + text + "\x1b[0m"
}

// agentInk colours an agent name the same way on every screen.
func agentInk(key string) string {
	if isOwnerKey(key) {
		return inkAccent
	}
	h := fnv.New32a()
	h.Write([]byte(key))
	return agentInks[h.Sum32()%uint32(len(agentInks))]
}

// agentLabel names the owner as the reader sees them: user is the window, telegram the phone.
func agentLabel(key string) string {
	switch key {
	case ownerAgentKey:
		return "you"
	case telegramAgentKey:
		return "you · tel."
	default:
		return key
	}
}

func (v workspaceView) entry(key string, width int) string {
	return v.paint(agentInk(key), fitText(agentLabel(key), width))
}

func columns(r rune) int {
	switch {
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), r == '‍':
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

// visibleColumns measures a painted row: escape sequences take no cells.
func visibleColumns(s string) int {
	n := 0
	escape := false
	for _, r := range s {
		switch {
		case escape:
			if r >= 0x40 && r <= 0x7e && r != '[' {
				escape = false
			}
		case r == 0x1b:
			escape = true
		default:
			n += columns(r)
		}
	}
	return n
}

func padVisible(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-visibleColumns(s)))
}

func fitText(s string, width int) string {
	s = terminal.OneLine(s)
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
	for _, line := range strings.Split(terminal.Clean(s), "\n") {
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

func (v workspaceView) rule(width int) string { return v.paint(inkMuted, strings.Repeat("─", width)) }

func (v workspaceView) section(title string, width int) string {
	title = fitText(title, width-3)
	return v.paint(inkTitle, title) + " " + v.paint(inkMuted, strings.Repeat("─", max(0, width-textColumns(title)-1)))
}

// workspaceColumn is one scrollable list; selStart..selEnd stays in view.
type workspaceColumn struct {
	rows     []string
	selStart int
	selEnd   int
	top      *int
}

func newColumn(top *int) workspaceColumn {
	return workspaceColumn{selStart: -1, selEnd: -1, top: top}
}

func (c *workspaceColumn) add(rows ...string) { c.rows = append(c.rows, rows...) }

// mark keeps the rows added since start in view.
func (c *workspaceColumn) mark(start int) {
	c.selStart, c.selEnd = start, len(c.rows)-1
}

// window returns room rows around the selection, scrolling as little as possible.
func (c workspaceColumn) window(room int) []string {
	top := 0
	if c.top != nil {
		top = *c.top
	}
	if len(c.rows) <= room {
		top = 0
	} else {
		if c.selStart >= 0 {
			top = min(top, c.selStart)
			top = max(top, c.selEnd-room+1)
			if c.selEnd-c.selStart+1 > room {
				top = c.selStart
			}
		}
		top = max(0, min(top, len(c.rows)-room))
	}
	if c.top != nil {
		*c.top = top
	}
	end := min(len(c.rows), top+room)
	rows := make([]string, room)
	copy(rows, c.rows[top:end])
	return rows
}

// workspaceBody is a tab's content: one column, or a list and its detail side by side.
type workspaceBody struct {
	left      workspaceColumn
	right     workspaceColumn
	split     bool
	leftWidth int
	// focusRight shows the detail alone when the terminal is too narrow for both.
	focusRight bool
}

// workspaceHint is one key in the footer; the main action is painted as a button.
type workspaceHint struct {
	key   string
	label string
	main  bool
}

const splitMinWidth = 72

// draw renders the tab bar, the body, a notice and the footer.
func (w *workspace) draw(out io.Writer, width, height int) {
	_, noColor := os.LookupEnv("NO_COLOR")
	view := workspaceView{width: max(4, width-2), color: !noColor && os.Getenv("TERM") != "dumb"}
	chrome := 4
	if w.notice != "" {
		chrome++
	}
	room := max(1, height-chrome)
	view.height = room
	w.bodyPage = room
	w.narrow = view.width < splitMinWidth

	body, hints := w.body(view)
	lines := []string{w.tabBar(view), view.rule(view.width)}
	lines = append(lines, view.compose(body, room)...)
	if w.notice != "" {
		lines = append(lines, view.paint(inkNotice, fitText(w.notice, view.width)))
	}
	lines = append(lines, view.rule(view.width), view.footer(hints))
	lines = lines[:min(len(lines), height)]

	fmt.Fprint(out, "\x1b[H "+strings.Join(lines, "\x1b[K\r\n ")+"\x1b[K\x1b[J")
}

// compose lays out one column or two with a divider; a narrow terminal shows the focused one.
func (v workspaceView) compose(body workspaceBody, room int) []string {
	if !body.split {
		return body.left.window(room)
	}
	if v.width < splitMinWidth {
		if body.focusRight {
			return body.right.window(room)
		}
		return body.left.window(room)
	}
	left := body.left.window(room)
	right := body.right.window(room)
	rows := make([]string, room)
	divider := v.paint(inkMuted, "│")
	for i := range rows {
		rows[i] = padVisible(left[i], body.leftWidth) + " " + divider + " " + right[i]
	}
	return rows
}

// splitWidths returns the list and detail widths of a two-column tab.
func (v workspaceView) splitWidths(list int) (int, int) {
	if v.width < splitMinWidth {
		return v.width, v.width
	}
	list = min(list, v.width/2)
	return list, v.width - list - 3
}

// tabBar shows the four tabs, the active one on volt, and how many items wait.
func (w *workspace) tabBar(v workspaceView) string {
	var parts []string
	for i, title := range tabTitles {
		if workspaceTab(i) == w.tab {
			parts = append(parts, v.paint(inkTab, " "+title+" "))
		} else {
			parts = append(parts, v.paint(inkDim, " "+title+" "))
		}
	}
	tabs := strings.Join(parts, " ")

	right, ink := "● server", inkGood
	switch {
	case w.directoryError != "":
		right, ink = "● server unavailable", inkError
	case w.waitingCount() > 0:
		right, ink = fmt.Sprintf("● waiting for you: %d", w.waitingCount()), inkWaiting
	}
	if visibleColumns(tabs)+textColumns(right)+2 > v.width {
		return tabs
	}
	return padVisible(tabs, v.width-textColumns(right)) + v.paint(ink, right)
}

func (v workspaceView) footer(hints []workspaceHint) string {
	var parts []string
	for _, hint := range hints {
		if hint.main {
			parts = append(parts, v.paint(inkAction, hint.key+" "+hint.label))
		} else {
			parts = append(parts, v.paint(inkMuted, hint.key+" "+hint.label))
		}
	}
	row := strings.Join(parts, v.paint(inkMuted, " · "))
	if visibleColumns(row) > v.width {
		// Drop trailing hints rather than cut a key in half.
		for len(parts) > 1 && visibleColumns(row) > v.width {
			parts = parts[:len(parts)-1]
			row = strings.Join(parts, v.paint(inkMuted, " · "))
		}
	}
	return row
}

// itemRow aligns a name column, a text column and a right meta column within width.
func (v workspaceView) itemRow(selected bool, width int, name string, nameWidth int, nameInk, text, meta, metaInk string) string {
	inner := width - 2
	nameWidth = min(nameWidth, inner)
	meta = fitText(meta, inner/2)
	metaWidth := textColumns(meta)
	textWidth := inner - nameWidth - 2
	if metaWidth > 0 {
		textWidth -= metaWidth + 2
	}
	name = padRight(fitText(name, nameWidth), nameWidth)
	body := ""
	if textWidth >= 6 {
		body = "  " + padRight(fitText(text, textWidth), textWidth)
	}
	gap := strings.Repeat(" ", max(0, inner-nameWidth-textColumns(body)-metaWidth))
	if selected {
		return v.paint(inkSelection, "› "+name+body+gap+meta)
	}
	return "  " + v.paint(nameInk, name) + body + gap + v.paint(metaInk, meta)
}

func (v workspaceView) field(label, value string, width int) []string {
	if value == "" {
		value = "—"
	}
	prefix := label + "  "
	if width < textColumns(prefix)+12 {
		return append([]string{v.paint(inkMuted, fitText(label, width))}, flowText(value, width)...)
	}
	rows := flowText(value, width-textColumns(prefix))
	rows[0] = v.paint(inkMuted, prefix) + rows[0]
	for i := 1; i < len(rows); i++ {
		rows[i] = strings.Repeat(" ", textColumns(prefix)) + rows[i]
	}
	return rows
}

func (v workspaceView) paintAll(ink string, rows []string) []string {
	for i, row := range rows {
		rows[i] = v.paint(ink, row)
	}
	return rows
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
