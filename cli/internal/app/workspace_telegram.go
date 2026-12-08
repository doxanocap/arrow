package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/telegram"
)

// The owner connects a bot without typing an ID: the CLI checks the token,
// waits for the owner's first message, writes config.env and restarts the server.
type telegramStep int

const (
	telegramOffer telegramStep = iota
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
}

func (w *workspace) telegramConnected() bool {
	return w.config["TELEGRAM_TOKEN"] != ""
}

func (w *workspace) openTelegram(ctx context.Context) {
	if w.telegram.step == telegramRestart {
		w.open(ctx, screenTelegram)
		return
	}
	w.open(ctx, screenTelegram)
	w.telegram = telegramFlow{step: telegramOffer}
}

// tokenInput is true while the input line holds a bot token, not a command.
func (w *workspace) tokenInput() bool {
	return w.screen == screenTelegram && w.telegram.step == telegramToken && !strings.HasPrefix(w.input, "/")
}

func (w *workspace) telegramSubmit(ctx context.Context) {
	f := &w.telegram
	switch f.step {
	case telegramOffer:
		if w.configErr != "" {
			f.err = w.configErr
			return
		}
		f.step, f.err = telegramToken, ""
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
	case telegramDone:
		w.open(ctx, screenHome)
	}
}

// telegramTick polls for the owner's message on the Telegram screen and
// finishes a pending restart wherever the owner has gone meanwhile.
func (w *workspace) telegramTick(ctx context.Context) {
	f := &w.telegram
	switch {
	case f.step == telegramRestart:
		f.step = telegramDone
		if err := restartServer(); err != nil {
			f.err = err.Error()
		}
		w.refresh(ctx)
	case f.step == telegramWaiting && w.screen == screenTelegram && f.err == "":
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

func (v workspaceView) telegramPane(w *workspace) workspacePane {
	f := w.telegram
	p := newPane("Telegram")
	p.hints = []string{"Esc отменить"}

	switch f.step {
	case telegramOffer:
		if w.telegramConnected() {
			p.rows = append(p.rows, "Telegram подключён. Подключить другого бота или владельца?")
		} else {
			p.rows = append(p.rows, "Подключить Telegram?")
		}
		p.rows = append(p.rows, "",
			v.paint(inkMuted, fitText("С Telegram мастеру можно писать с телефона. Arrow работает и без него.", v.width)))
		p.hints = []string{"Enter подключить", "Esc позже"}
	case telegramToken:
		p.rows = append(p.rows, v.telegramSteps(f)...)
		p.rows = append(p.rows, "",
			"Откройте @BotFather в Telegram, создайте бота командой /newbot",
			"и вставьте его токен в строку ниже. Токен не показывается.")
		p.hints = []string{"Enter проверить", "Esc отменить"}
	case telegramWaiting:
		p.rows = append(p.rows, v.telegramSteps(f)...)
		left := max(0, telegramWait-time.Since(f.since)).Round(time.Second)
		p.rows = append(p.rows, "",
			"Напишите боту @"+f.bot+" любое сообщение: t.me/"+f.bot,
			v.paint(inkMuted, fmt.Sprintf("Жду сообщение, осталось %d:%02d.", int(left.Minutes()), int(left.Seconds())%60)))
	case telegramRestart:
		p.rows = append(p.rows, v.telegramSteps(f)...)
		p.rows = append(p.rows, "", "Записываю настройки и перезапускаю сервер…")
		p.hints = nil
	case telegramDone:
		if f.err == "" {
			p.rows = append(p.rows, v.paint(inkGood, "Telegram подключён."), "")
			p.rows = append(p.rows, v.field("Бот     ", "@"+f.bot)...)
			p.rows = append(p.rows, v.field("Владелец", telegramName(f.owner))...)
			p.rows = append(p.rows, v.field("Мастер  ", f.master)...)
		} else {
			p.rows = append(p.rows, "Telegram не подключён до конца.")
		}
		p.hints = []string{"Enter на главную", "/ Telegram повторить"}
	}
	if f.err != "" {
		p.rows = append(p.rows, "")
		p.rows = append(p.rows, v.paintAll(inkError, flowText(f.err, v.width))...)
	}
	return p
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

func (v workspaceView) paintAll(ink string, rows []string) []string {
	for i, row := range rows {
		rows[i] = v.paint(ink, row)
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
		return "Telegram не подключён: мастеру нельзя писать с телефона · / Telegram"
	}
	if status == nil {
		return ""
	}
	if master := status.Master; master != "" {
		for _, agent := range status.Agents {
			if agent.Key == master && !agent.Available {
				return "Мастер " + master + " недоступен: " + oneLine(deref(agent.Error)) + " · / Система"
			}
		}
	}
	if failure := status.LastError; failure != nil && time.Since(failure.At) < 2*time.Minute {
		return "Ошибка " + failure.At.Local().Format("15:04") + ": " + oneLine(joinParts(failure.Job, failure.Error)) + " · / Система"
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
