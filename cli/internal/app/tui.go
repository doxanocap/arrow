package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

type listPage struct {
	Records []listRecord
	Next    string
}

type listRecord struct {
	Message engine.Message
	Agent   engine.Agent
}

func decodeList(operation string, raw []byte) (listPage, error) {
	var p listPage
	if operation == "agents" {
		var agents []engine.Agent
		if err := json.Unmarshal(raw, &agents); err != nil {
			return p, err
		}
		for _, agent := range agents {
			p.Records = append(p.Records, listRecord{Agent: agent})
		}
		return p, nil
	}
	var body engine.MessagePage
	if err := json.Unmarshal(raw, &body); err != nil {
		return p, err
	}
	for _, message := range body.Messages {
		p.Records = append(p.Records, listRecord{Message: message})
	}
	p.Next = body.Next
	return p, nil
}

func field(row listRecord, key string) string {
	var value string
	switch key {
	case "agent_id":
		value = row.Agent.ID
	case "role":
		value = row.Agent.Role
	case "description":
		value = row.Agent.Description
	case "cwd":
		if row.Agent.CWD != nil {
			value = *row.Agent.CWD
		}
	case "id":
		value = row.Message.ID

	case "from":
		value = row.Message.From
		if value == "" {
			value = row.Message.Source
		}
	case "to":
		value = row.Message.To
	case "type":
		value = string(row.Message.Type)
	case "text":
		value = row.Message.Text
	case "ack_at":
		if row.Message.AckAt != nil {
			value = *row.Message.AckAt
		}
	case "timeout_at":
		if row.Message.TimeoutAt != nil {
			value = *row.Message.TimeoutAt
		}
	}
	return cleanTerminal(value)
}

// Untrusted message content must never become terminal control sequences.
func cleanTerminal(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}
func oneLine(s string) string { return strings.ReplaceAll(cleanTerminal(s), "\n", " ") }
func shorten(s string, n int) string {
	r := []rune(oneLine(s))
	if n <= 0 {
		return ""
	}
	if len(r) > n {
		if n == 1 {
			return "…"
		}
		return string(r[:n-1]) + "…"
	}
	return string(r)
}
func state(row listRecord) string {
	message := row.Message
	switch {
	case message.Type == types.MessageSteer:
		if message.SteerState != nil {
			switch *message.SteerState {
			case "queued":
				return "Передано в сессию"
			case "applied":
				return "Применено"
			case "rejected":
				return "Отклонено"
			case "unknown":
				return "Исход неизвестен"
			}
		}
		return "Ожидает доставки"
	case message.AckAt != nil:
		return "ACK получен"
	case message.Type == types.MessageResponse:
		if message.ReceivedAt != nil {
			return "Прочитан · ожидает ACK"
		}
		return "Ожидает ACK"
	case message.RespondedAt != nil:
		return "Ответ сохранён"
	case message.ReceivedAt != nil:
		return "Принято"
	default:
		return "Ожидает принятия"
	}
}
func deliveryState(message engine.Message) string {
	if message.DeliveryState == nil {
		return ""
	}
	switch *message.DeliveryState {
	case "pending":
		return "Ожидает отправки"
	case "queued":
		return "Передано на доставку"
	case "unknown":
		return "Доставка неизвестна"
	default:
		return "Доставка: " + oneLine(*message.DeliveryState)
	}
}
func listTitle(op string) string {
	switch op {
	case "inbox":
		return "Входящие"
	case "history":
		return "История"
	case "agents":
		return "Агенты"
	case "timeouts":
		return "Просрочено"
	}
	return op
}
func rowLabel(op string, row listRecord, peerID string) string {
	id := field(row, "id")
	from, to := field(row, "from"), field(row, "to")
	switch op {
	case "agents":
		return field(row, "agent_id") + "  " + field(row, "role")
	case "timeouts":
		return "#" + id + "  " + to + "  срок " + field(row, "timeout_at")
	default:
		peer, direction := from, "←"
		if op == "history" && to == peerID && from != peerID {
			peer, direction = to, "→"
		}
		if op != "history" {
			direction = ""
		}
		kind := "Запрос"
		switch types.MessageType(field(row, "type")) {
		case types.MessageResponse:
			kind = "Ответ"
		case types.MessageSteer:
			kind = "Уточнение"
		}
		sentAt := row.Message.SentAt
		if parsed, err := time.Parse(time.RFC3339Nano, sentAt); err == nil {
			sentAt = parsed.Format("15:04")
		}
		return oneLine(sentAt) + "  #" + id + "  " + direction + " " + peer + "  " + kind + "  " + state(row) + "  " + oneLine(field(row, "text"))
	}
}
func detail(op string, row listRecord, peerID string) string {
	switch op {
	case "agents":
		return field(row, "agent_id") + "  " + field(row, "role") + "\n" + field(row, "cwd") + "\n" + field(row, "description")
	case "timeouts":
		return "#" + field(row, "id") + " → " + field(row, "to") + "\nСрок: " + field(row, "timeout_at") + "\n" + field(row, "text")
	default:
		result := "#" + field(row, "id") + "  " + field(row, "from") + " → " + field(row, "to") + "  " + state(row) + "\n" + field(row, "text")
		if delivery := deliveryState(row.Message); delivery != "" {
			result += "\nДоставка: " + delivery
		}
		for _, fact := range []struct {
			label string
			value *string
		}{
			{"Отправлено", &row.Message.SentAt},
			{"Принято", row.Message.ReceivedAt},
			{"Срок", row.Message.TimeoutAt},
			{"Получен ответ", row.Message.RespondedAt},
			{"ID ответа", row.Message.ResponseID},
			{"UID источника", row.Message.ParentUID},
			{"ID цепочки", row.Message.RequestID},
			{"ACK", row.Message.AckAt},
		} {
			if fact.value != nil && *fact.value != "" {
				result += "\n" + fact.label + ": " + oneLine(*fact.value)
			}
		}
		isIncoming := op == "inbox" || (op == "history" && field(row, "from") == peerID && field(row, "to") != peerID)
		if isIncoming && types.MessageType(field(row, "type")) == types.MessageResponse && field(row, "ack_at") == "" {
			result += "\n\nПодтвердить получение: arrow cli ack --message_id=" + field(row, "id")
		}
		return result
	}
}
func wrapText(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, line := range strings.Split(cleanTerminal(s), "\n") {
		r := []rune(line)
		if len(r) == 0 {
			out = append(out, "")
			continue
		}
		for len(r) > width {
			out = append(out, string(r[:width]))
			r = r[width:]
		}
		out = append(out, string(r))
	}
	return out
}
func terminalCommand(in *os.File, args ...string) ([]byte, error) {
	c := exec.Command("stty", args...)
	c.Stdin = in
	return c.Output()
}
func isTerminal(v any) (*os.File, bool) {
	f, ok := v.(*os.File)
	if !ok {
		return nil, false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil, false
	}
	_, err = terminalCommand(f, "-g")
	return f, err == nil
}
func terminalSize(in *os.File) (int, int) {
	out, err := terminalCommand(in, "size")
	if err != nil {
		return 80, 24
	}
	var rows, cols int
	if _, err = fmt.Sscan(string(out), &rows, &cols); err != nil || rows < 4 || cols < 10 {
		return 80, 24
	}
	return cols, rows
}

func viewList(ctx context.Context, in *os.File, out io.Writer, client *engine.Client, cmd command, raw []byte) error {
	page, err := decodeList(cmd.name, raw)
	if err != nil {
		return err
	}
	previous, err := terminalCommand(in, "-g")
	if err != nil {
		return err
	}
	previous = []byte(strings.TrimSpace(string(previous)))
	if _, err = terminalCommand(in, "raw", "-echo"); err != nil {
		return err
	}
	defer func() {
		_, _ = terminalCommand(in, string(previous))
		fmt.Fprint(out, "\x1b[?1049l\x1b[?25h")
	}()
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l")
	reader := bufio.NewReader(in)
	selected, offset, detailOffset := 0, 0, 0
	expanded := false
	notice := ""
	for {
		width, height := terminalSize(in)
		lines := []string{"\x1b[1mArrow / " + listTitle(cmd.name) + "\x1b[0m", ""}
		if expanded && len(page.Records) > 0 {
			text := wrapText(detail(cmd.name, page.Records[selected], cmd.id), width-2)
			max := height - 4
			if detailOffset > len(text)-1 {
				detailOffset = 0
			}
			end := detailOffset + max
			if end > len(text) {
				end = len(text)
			}
			lines = append(lines, text[detailOffset:end]...)
			lines = append(lines, "Esc назад   ↑↓ прокрутка   q выход")
		} else {
			per := 1
			if width < 80 {
				per = 2
			}
			preview := 5
			if height < 14 {
				preview = 0
			}
			available := (height - 4 - preview) / per
			if available < 1 {
				available = 1
			}
			if selected < offset {
				offset = selected
			}
			if selected >= offset+available {
				offset = selected - available + 1
			}
			if len(page.Records) == 0 {
				if cmd.name == "inbox" {
					lines = append(lines, "Входящих сообщений нет")
				} else {
					lines = append(lines, "Нет записей")
				}
			}
			for i := offset; i < len(page.Records) && i < offset+available; i++ {
				row := page.Records[i]
				marker := "  "
				if i == selected {
					marker = "› "
				}
				label := rowLabel(cmd.name, row, cmd.id)
				if per == 2 && (cmd.name == "inbox" || cmd.name == "history" || cmd.name == "timeouts") {
					text := oneLine(field(row, "text"))
					label = strings.TrimSuffix(label, text)
					lines = append(lines, marker+shorten(label, width-2), "  "+shorten(text, width-2))
				} else {
					lines = append(lines, marker+shorten(label, width-2))
				}
			}
			if preview > 0 && len(page.Records) > 0 {
				lines = append(lines, strings.Repeat("─", width-1))
				parts := wrapText(detail(cmd.name, page.Records[selected], cmd.id), width)
				if len(parts) > 3 {
					parts = parts[:3]
				}
				lines = append(lines, parts...)
			}
			footer := "↑↓ выбор   Enter весь текст   q выход"
			if page.Next != "" {
				footer += "   n следующая страница"
			}
			lines = append(lines, footer)
			if notice != "" {
				lines = append(lines, shorten(notice, width))
			}
		}
		fmt.Fprint(out, "\x1b[H\x1b[2J"+strings.Join(lines, "\r\n"))
		b, err := reader.ReadByte()
		if err != nil {
			return err
		}
		switch b {
		case 'q', 3:
			return nil
		case '\r', '\n':
			if len(page.Records) > 0 {
				expanded = true
				detailOffset = 0
			}
		case 'n':
			if !expanded && page.Next != "" {
				next := cmd
				next.page.After = page.Next
				res, e := execute(ctx, client, next)
				if e != nil {
					notice = "Не удалось загрузить страницу"
				} else if p, e := decodeList(cmd.name, res.Body); e != nil {
					notice = "Некорректная страница"
				} else {
					page = p
					cmd = next
					selected = 0
					offset = 0
					notice = ""
				}
			}
		case 27:
			if reader.Buffered() == 0 {
				expanded = false
				continue
			}
			b2, _ := reader.ReadByte()
			if b2 != '[' {
				expanded = false
				continue
			}
			b3, _ := reader.ReadByte()
			delta := 0
			if b3 == 'A' {
				delta = -1
			}
			if b3 == 'B' {
				delta = 1
			}
			if expanded {
				detailOffset += delta
				if detailOffset < 0 {
					detailOffset = 0
				}
			} else if len(page.Records) > 0 {
				selected += delta
				if selected < 0 {
					selected = 0
				}
				if selected >= len(page.Records) {
					selected = len(page.Records) - 1
				}
			}
		}
	}
}
