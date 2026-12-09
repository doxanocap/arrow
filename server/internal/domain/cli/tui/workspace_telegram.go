package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/install"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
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
	w.settingsTab.section, w.settingsTab.focus = sectionTelegram, true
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
	return w.tab == tabSettings && w.settingsTab.section == sectionTelegram && w.telegram.step == telegramToken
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
		if !f.force && install.ClaudeTurnRunning() {
			f.claudeTurn = true
			return
		}
		f.step, f.claudeTurn, f.force = telegramDone, false, false
		if err := install.RestartServer(ctx); err != nil {
			f.err = err.Error()
		}
		w.refresh(ctx)
	case f.step == telegramWaiting && w.telegramOpen() && f.err == "":
		if time.Since(f.since) > telegramWait {
			f.err = "No message arrived in 5 minutes. Enter waits again, Esc cancels."
			return
		}
		updates, err := f.client.Updates(ctx, f.offset)
		if err != nil {
			f.err = telegramProblem(err) + " Enter retries."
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
	return w.tab == tabSettings && w.settingsTab.section == sectionTelegram
}

func (w *workspace) connectTelegram(ctx context.Context, owner telegram.User) {
	f := &w.telegram
	// Confirm the greeting so the server does not forward it to the master.
	_, _ = f.client.Updates(ctx, f.offset)

	config, err := home.ReadConfig()
	if err != nil {
		f.step, f.err = telegramDone, err.Error()
		return
	}
	master := config["TELEGRAM_MASTER"]
	if master == "" {
		master = home.DefaultMaster(config)
	}
	err = home.WriteConfig(map[string]string{
		"TELEGRAM_TOKEN":    f.token,
		"TELEGRAM_OWNER_ID": strconv.FormatInt(owner.ID, 10),
		"TELEGRAM_MASTER":   master,
	})
	if err != nil {
		f.step, f.err = telegramDone, "Cannot write config.env: "+terminal.OneLine(err.Error())
		return
	}
	_ = f.client.Send(ctx, owner.ID, "Arrow is connected. Write here; the master "+master+" will answer.")
	f.owner, f.master = owner, master
	f.client, f.token = nil, ""
	f.step = telegramRestart
}

func telegramProblem(err error) string {
	switch {
	case errors.Is(err, telegram.ErrToken):
		return "This does not look like a token. Copy it from @BotFather in full."
	case errors.Is(err, telegram.ErrUnauthorized):
		return "Telegram did not accept the token. Check it in @BotFather."
	case errors.Is(err, telegram.ErrConflict):
		return "Another process already reads this bot: an earlier Arrow connection or a webhook."
	case errors.Is(err, telegram.ErrUnavailable):
		return "Telegram is not available. Check the network."
	default:
		return terminal.OneLine(err.Error())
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
			col.add(v.paint(inkGood, "Telegram connected."), "")
			col.add(v.field("Owner   ", w.config["TELEGRAM_OWNER_ID"], width)...)
			col.add(v.field("Master  ", w.config["TELEGRAM_MASTER"], width)...)
			col.add("", v.paint(inkMuted, fitText("You can connect another bot or owner again.", width)))
			return []workspaceHint{{key: "Enter", label: "reconnect", main: true}, {key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
		}
		col.add("Telegram is not connected.", "")
		col.add(v.paintAll(inkMuted, flowText("With Telegram you can write to the master from your phone. Arrow works without it.", width))...)
		return []workspaceHint{{key: "Enter", label: "connect", main: true}, {key: "↑↓", label: "section"}, {key: "←→", label: "tabs"}}
	case telegramToken:
		col.add(v.telegramSteps(f)...)
		col.add("")
		col.add(flowText("Open @BotFather in Telegram, create a bot with /newbot and paste its token. The token is not shown.", width)...)
		col.add("", v.paint(inkAccent, "› ")+strings.Repeat("•", min(utf8.RuneCountInString(w.input), 24))+"▏")
	case telegramWaiting:
		col.add(v.telegramSteps(f)...)
		left := max(0, telegramWait-time.Since(f.since)).Round(time.Second)
		col.add("", fitText("Send the bot @"+f.bot+" any message: t.me/"+f.bot, width),
			v.paint(inkMuted, fmt.Sprintf("Waiting for the message, %d:%02d left.", int(left.Minutes()), int(left.Seconds())%60)))
	case telegramRestart:
		col.add(v.telegramSteps(f)...)
		col.add("")
		if f.claudeTurn && !f.force {
			col.add(v.paintAll(inkError, flowText("Settings saved. A claude -p turn is running: a restart will cut it off.", width))...)
			col.add(v.paint(inkMuted, "Enter restarts now, or wait for the turn to end."))
			return []workspaceHint{{key: "Enter", label: "restart now", main: true}}
		}
		col.add("Saving the settings and restarting the server…")
		return []workspaceHint{}
	case telegramDone:
		if f.err == "" {
			col.add(v.paint(inkGood, "Telegram connected."), "")
			col.add(v.field("Bot     ", "@"+f.bot, width)...)
			col.add(v.field("Owner   ", telegramName(f.owner), width)...)
			col.add(v.field("Master  ", f.master, width)...)
		} else {
			col.add("Telegram setup did not finish.")
		}
	}
	if f.err != "" {
		col.add("")
		col.add(v.paintAll(inkError, flowText(f.err, width))...)
	}
	switch f.step {
	case telegramToken:
		return []workspaceHint{{key: "Enter", label: "check token", main: true}, {key: "Esc", label: "cancel"}}
	case telegramWaiting:
		return []workspaceHint{{key: "Esc", label: "cancel"}}
	default:
		return []workspaceHint{{key: "Enter", label: "connect again", main: true}, {key: "Esc", label: "done"}}
	}
}

// telegramSteps shows the three steps with the finished ones checked.
func (v workspaceView) telegramSteps(f telegramFlow) []string {
	steps := []struct{ label, done string }{
		{"Bot token", "@" + f.bot},
		{"Message to the bot", telegramName(f.owner)},
		{"Server restart", ""},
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
		return "Telegram is not connected: you cannot write to the master from the phone · Settings → Telegram"
	}
	if status == nil {
		return ""
	}
	if master := status.Master; master != "" {
		for _, entry := range status.Agents {
			if entry.Key == master && !entry.Available {
				return "Master " + master + " unavailable: " + terminal.OneLine(deref(entry.Error)) + " · Settings → Server"
			}
		}
	}
	if failure := status.LastError; failure != nil && time.Since(failure.At) < 2*time.Minute {
		return "Error " + failure.At.Local().Format("15:04") + ": " + terminal.OneLine(joinParts(failure.Job, failure.Error)) + " · Settings → Server"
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
