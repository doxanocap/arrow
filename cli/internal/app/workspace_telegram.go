package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/telegram"
)

// The owner connects a bot without typing an ID: the CLI checks the token,
// waits for the owner's first message, writes config.env and restarts the server.
type telegramStep int

const (
	telegramIdle telegramStep = iota
	telegramToken
	telegramWaiting
	telegramRestart
	telegramDone
)

const (
	telegramWait    = 5 * time.Minute
	telegramTimeout = 10 * time.Second
)

type telegramFlow struct {
	step   telegramStep
	client *telegram.Client
	token  string
	bot    string
	offset int64
	since  time.Time
	owner  telegram.User
	master string
	err    string
	// claudeTurn holds the restart while a claude -p turn runs, until the owner confirms.
	claudeTurn bool
	force      bool
}

// busy is true while the flow needs the owner's input or is restarting the server.
func (f telegramFlow) busy() bool {
	return f.step == telegramToken || f.step == telegramWaiting || f.step == telegramRestart
}

func (w *workspace) telegramConnected() bool {
	return w.config["TELEGRAM_TOKEN"] != ""
}

// openTelegram starts the connection on the Settings tab at the token step.
func (w *workspace) openTelegram(ctx context.Context) {
	w.openTab(ctx, tabSettings)
	w.section, w.settingsFocus = sectionTelegram, true
	if w.telegram.step == telegramRestart {
		return
	}
	w.input = ""
	if w.configErr != "" {
		w.telegram = telegramFlow{step: telegramDone, err: w.configErr}
		return
	}
	w.telegram = telegramFlow{step: telegramToken}
}

// tokenInput is true while typed text is a bot token.
func (w *workspace) tokenInput() bool {
	return w.tab == tabSettings && w.section == sectionTelegram && w.telegram.step == telegramToken
}

func (w *workspace) telegramSubmit(ctx context.Context) {
	f := &w.telegram
	switch f.step {
	case telegramIdle, telegramDone:
		w.openTelegram(ctx)
	case telegramToken:
		token := strings.TrimSpace(w.input)
		w.input = ""
		f.err = ""
		client, err := telegram.New(w.config["TELEGRAM_HOST"], token, telegramTimeout)
		if err != nil {
			f.err = telegramProblem(err)
			return
		}
		me, err := client.Me(ctx)
		if err != nil {
			f.err = telegramProblem(err)
			return
		}
		// Messages sent before this moment are not the owner's answer.
		latest, err := client.Updates(ctx, -1)
		if err != nil {
			f.err = telegramProblem(err)
			return
		}
		f.offset = 0
		if len(latest) > 0 {
			f.offset = latest[len(latest)-1].UpdateID + 1
		}
		f.client, f.token, f.bot = client, token, me.Username
		f.step, f.since = telegramWaiting, time.Now()
	case telegramWaiting:
		if f.err != "" {
			f.since, f.err = time.Now(), ""
		}
	case telegramRestart:
		if f.claudeTurn {
			f.force = true
		}
	}
}

// telegramTick polls for the owner's message while the Telegram section is
// open and finishes a pending restart wherever the owner has gone meanwhile.
func (w *workspace) telegramTick(ctx context.Context) {
	f := &w.telegram
	switch {
	case f.step == telegramRestart:
		if !f.force && claudeTurnRunning() {
			f.claudeTurn = true
			return
		}
		f.step, f.claudeTurn, f.force = telegramDone, false, false
		if err := restartServer(ctx); err != nil {
			f.err = err.Error()
		}
		w.refresh(ctx)
	case f.step == telegramWaiting && w.telegramOpen() && f.err == "":
		if time.Since(f.since) > telegramWait {
			f.err = "Сообщение не пришло за 5 минут. Enter ждать снова, Esc отменить."
			return
		}
		updates, err := f.client.Updates(ctx, f.offset)
		if err != nil {
			f.err = telegramProblem(err) + " Enter повторить."
			return
		}
		for _, update := range updates {
			f.offset = update.UpdateID + 1
			message := update.Message
			if message != nil && message.From != nil && !message.From.IsBot && message.Chat.Type == "private" {
				w.connectTelegram(ctx, *message.From)
				return
			}
		}
	}
}

func (w *workspace) telegramOpen() bool {
	return w.tab == tabSettings && w.section == sectionTelegram
}

func (w *workspace) connectTelegram(ctx context.Context, owner telegram.User) {
	f := &w.telegram
	// Confirm the greeting so the server does not forward it to the master.
	_, _ = f.client.Updates(ctx, f.offset)

	config, err := readConfig()
	if err != nil {
		f.step, f.err = telegramDone, err.Error()
		return
	}
	master := config["TELEGRAM_MASTER"]
	if master == "" {
		master = defaultMaster(config)
	}
	err = writeConfig(map[string]string{
		"TELEGRAM_TOKEN":    f.token,
		"TELEGRAM_OWNER_ID": strconv.FormatInt(owner.ID, 10),
		"TELEGRAM_MASTER":   master,
	})
	if err != nil {
		f.step, f.err = telegramDone, "Не удалось записать config.env: "+oneLine(err.Error())
		return
	}
	_ = f.client.Send(ctx, owner.ID, "Arrow подключён. Пишите сюда, ответит мастер "+master+".")
	f.owner, f.master = owner, master
	f.client, f.token = nil, ""
	f.step = telegramRestart
}

func telegramProblem(err error) string {
	switch {
	case errors.Is(err, telegram.ErrToken):
		return "Это не похоже на токен. Скопируйте его из @BotFather целиком."
	case errors.Is(err, telegram.ErrUnauthorized):
		return "Telegram не принял токен. Проверьте его в @BotFather."
	case errors.Is(err, telegram.ErrConflict):
		return "Этого бота уже читает другой процесс: прежнее подключение Arrow или вебхук."
	case errors.Is(err, telegram.ErrUnavailable):
		return "Telegram недоступен. Проверьте сеть."
	default:
		return oneLine(err.Error())
	}
}

func telegramName(user telegram.User) string {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if user.Username != "" {
		name = joinParts(name, "@"+user.Username)
	}
	return name
}

func (v workspaceView) telegramDetail(w *workspace, col *workspaceColumn, width int) []workspaceHint {
	f := w.telegram
	switch f.step {
	case telegramIdle:
		if w.telegramConnected() {
			col.add(v.paint(inkGood, "Telegram подключён."), "")
			col.add(v.field("Владелец", w.config["TELEGRAM_OWNER_ID"], width)...)
			col.add(v.field("Мастер  ", w.config["TELEGRAM_MASTER"], width)...)
			col.add("", v.paint(inkMuted, fitText("Подключить другого бота или владельца можно заново.", width)))
			return []workspaceHint{{key: "Enter", label: "переподключить", main: true}, {key: "↑↓", label: "раздел"}, {key: "←→", label: "вкладки"}}
		}
		col.add("Telegram не подключён.", "")
		col.add(v.paintAll(inkMuted, flowText("С Telegram мастеру можно писать с телефона. Arrow работает и без него.", width))...)
		return []workspaceHint{{key: "Enter", label: "подключить", main: true}, {key: "↑↓", label: "раздел"}, {key: "←→", label: "вкладки"}}
	case telegramToken:
		col.add(v.telegramSteps(f)...)
		col.add("")
		col.add(flowText("Откройте @BotFather в Telegram, создайте бота командой /newbot и вставьте его токен. Токен не показывается.", width)...)
		col.add("", v.paint(inkAccent, "› ")+strings.Repeat("•", min(utf8.RuneCountInString(w.input), 24))+"▏")
	case telegramWaiting:
		col.add(v.telegramSteps(f)...)
		left := max(0, telegramWait-time.Since(f.since)).Round(time.Second)
		col.add("", fitText("Напишите боту @"+f.bot+" любое сообщение: t.me/"+f.bot, width),
			v.paint(inkMuted, fmt.Sprintf("Жду сообщение, осталось %d:%02d.", int(left.Minutes()), int(left.Seconds())%60)))
	case telegramRestart:
		col.add(v.telegramSteps(f)...)
		col.add("")
		if f.claudeTurn && !f.force {
			col.add(v.paintAll(inkError, flowText("Настройки записаны. Идёт ход claude -p: перезапуск оборвёт его.", width))...)
			col.add(v.paint(inkMuted, "Enter перезапустить сейчас или дождитесь конца хода."))
			return []workspaceHint{{key: "Enter", label: "перезапустить сейчас", main: true}}
		}
		col.add("Записываю настройки и перезапускаю сервер…")
		return []workspaceHint{}
	case telegramDone:
		if f.err == "" {
			col.add(v.paint(inkGood, "Telegram подключён."), "")
			col.add(v.field("Бот     ", "@"+f.bot, width)...)
			col.add(v.field("Владелец", telegramName(f.owner), width)...)
			col.add(v.field("Мастер  ", f.master, width)...)
		} else {
			col.add("Telegram не подключён до конца.")
		}
	}
	if f.err != "" {
		col.add("")
		col.add(v.paintAll(inkError, flowText(f.err, width))...)
	}
	switch f.step {
	case telegramToken:
		return []workspaceHint{{key: "Enter", label: "проверить токен", main: true}, {key: "Esc", label: "отменить"}}
	case telegramWaiting:
		return []workspaceHint{{key: "Esc", label: "отменить"}}
	default:
		return []workspaceHint{{key: "Enter", label: "подключить снова", main: true}, {key: "Esc", label: "готово"}}
	}
}

// telegramSteps shows the three steps with the finished ones checked.
func (v workspaceView) telegramSteps(f telegramFlow) []string {
	steps := []struct{ label, done string }{
		{"Токен бота", "@" + f.bot},
		{"Сообщение боту", telegramName(f.owner)},
		{"Перезапуск сервера", ""},
	}
	current := map[telegramStep]int{telegramToken: 0, telegramWaiting: 1, telegramRestart: 2}[f.step]
	var rows []string
	for i, step := range steps {
		switch {
		case i < current:
			rows = append(rows, v.paint(inkGood, "✓ ")+padRight(step.label, 20)+v.paint(inkMuted, step.done))
		case i == current:
			rows = append(rows, v.paint(inkAccent, "› "+step.label))
		default:
			rows = append(rows, v.paint(inkMuted, "  "+step.label))
		}
	}
	return rows
}

// readStatus keeps the previous state on failure: the server error is shown
// separately, and an older server without /status yields no reasons.
func (w *workspace) readStatus(ctx context.Context) {
	result, err := w.client.Status(ctx)
	if err != nil {
		w.status = nil
		return
	}
	var status engine.Status
	if json.Unmarshal(result.Body, &status) != nil {
		w.status = nil
		return
	}
	w.status = &status
}

// attention names the one reason the owner should act on, from /status;
// Arrow works without Telegram, so this is a line on Home, not a step.
func (w *workspace) attention() string {
	if w.directoryError != "" {
		return ""
	}
	status := w.status
	enabled := w.telegramConnected()
	if status != nil {
		enabled = status.Telegram.Enabled
	}
	if !enabled {
		return "Telegram не подключён: мастеру нельзя писать с телефона · Настройки → Telegram"
	}
	if status == nil {
		return ""
	}
	if master := status.Master; master != "" {
		for _, agent := range status.Agents {
			if agent.Key == master && !agent.Available {
				return "Мастер " + master + " недоступен: " + oneLine(deref(agent.Error)) + " · Настройки → Сервер"
			}
		}
	}
	if failure := status.LastError; failure != nil && time.Since(failure.At) < 2*time.Minute {
		return "Ошибка " + failure.At.Local().Format("15:04") + ": " + oneLine(joinParts(failure.Job, failure.Error)) + " · Настройки → Сервер"
	}
	return ""
}

// deref reads an optional server text.
func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
