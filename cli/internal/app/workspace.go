package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

// screen is one view of the window; the palette and forms are drawn over it.
type screen int

const (
	screenHome screen = iota
	screenChat
	screenChain
	screenAgents
	screenSystem
	screenHelp
	screenTelegram
)

// ownerHarness marks the installation owner, who acts from the window as user.
const ownerHarness = "owner"

const (
	workspaceTick         = 2 * time.Second
	workspaceRefreshEvery = 10 * time.Second
)

type workspace struct {
	client       *engine.Client
	session      sessionIdentity
	self         engine.Agent
	identityHint string

	screen  screen
	agents  []engine.Agent
	mailbox string
	history []engine.Message
	peer    string

	homeIndex  int
	chatIndex  int
	chainIndex int
	agentIndex int
	chainFrom  screen
	chainID    string
	chain      []engine.Message
	scroll     int
	listTop    int
	bodyPage   int

	input        string
	paletteIndex int
	form         *workspaceForm
	notice       string
	system       systemState
	telegram     telegramFlow
	config       map[string]string
	feed         []engine.Message
	phone        []engine.Message
	status       *engine.Status
	configErr    string
	quit         bool

	directoryError string
	historyError   string
	chainError     string
	refreshedAt    time.Time
}

func runWorkspace(ctx context.Context, in *os.File, out io.Writer) error {
	client, err := engine.New(localConnection(), 5*time.Second)
	if err != nil {
		return err
	}
	defer client.Close()

	w := workspace{client: client, screen: screenHome}
	client.SetIdentity("", clientVersion)
	session, problem := currentSession()
	// The window belongs to the owner: the installation token stands for user.
	if token := nativeRuntime()["TOKEN"]; token != "" {
		session, problem = sessionIdentity{harness: ownerHarness, id: token}, nil
	}
	switch {
	case problem != nil:
		w.identityHint = problem.Message
	case session.id != "":
		key, problem := session.header()
		if problem != nil {
			w.identityHint = problem.Message
		} else {
			w.session = session
			client.SetIdentity(key, clientVersion)
		}
	}

	previous, err := terminalCommand(in, "-g")
	if err != nil {
		return err
	}
	if _, err := terminalCommand(in, "raw", "-echo"); err != nil {
		return err
	}
	defer func() {
		terminalCommand(in, strings.TrimSpace(string(previous)))
		fmt.Fprint(out, "\x1b[?2004l\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l")
	}()
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004hЗагрузка Arrow…")
	w.refresh(ctx)
	if w.configErr == "" && !w.telegramConnected() {
		w.openTelegram(ctx)
	}

	// The reader goroutine stops sending once the window has closed; its blocked
	// read ends with the process, as stdin cannot be interrupted portably.
	done := make(chan struct{})
	defer close(done)
	events := make(chan workspaceEvent)
	go readWorkspaceInput(bufio.NewReader(in), events, done)

	ticker := time.NewTicker(workspaceTick)
	defer ticker.Stop()
	for {
		width, height := terminalSize(in)
		w.draw(out, width, height)

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			w.tick(ctx)
		case event := <-events:
			if event.err != nil {
				return event.err
			}
			if w.handle(ctx, event) {
				return nil
			}
		}
	}
}

// tick keeps the window current without moving the selection or the input.
func (w *workspace) tick(ctx context.Context) {
	w.telegramTick(ctx)
	if w.form != nil {
		return
	}
	if w.screen == screenSystem {
		w.readSystem(ctx, false)
	}
	if time.Since(w.refreshedAt) >= workspaceRefreshEvery {
		w.refresh(ctx)
	}
}

func (w *workspace) open(ctx context.Context, next screen) {
	w.screen = next
	w.input, w.paletteIndex = "", 0
	w.scroll, w.listTop = 0, 0
	switch next {
	case screenAgents:
		w.agentIndex = max(0, slices.IndexFunc(w.agents, func(agent engine.Agent) bool { return agent.ID == w.mailbox }))
	case screenSystem:
		w.readSystem(ctx, true)
	}
}

// back follows the reading path: chain to chat, chat to home, other screens to home.
func (w *workspace) back(ctx context.Context) {
	switch w.screen {
	case screenHome:
		return
	case screenTelegram:
		if w.telegram.step != telegramRestart {
			w.telegram = telegramFlow{}
		}
		w.screen = screenHome
	case screenChain:
		w.chainID, w.chain = "", nil
		w.screen = w.chainFrom
		if w.screen == screenChain {
			w.screen = screenChat
		}
	default:
		w.screen = screenHome
	}
	w.scroll, w.listTop = 0, 0
}

func (w *workspace) openChat(peer string, selected string) {
	w.peer = peer
	w.screen = screenChat
	w.input, w.paletteIndex = "", 0
	w.listTop = 0
	rows := w.chatMessages()
	w.chatIndex = len(rows) - 1
	for i, m := range rows {
		if m.ID == selected {
			w.chatIndex = i
		}
	}
}

func (w *workspace) openChain(ctx context.Context, m engine.Message) {
	// A steer outside a request has no chain; it opens on its own.
	if m.RequestID == nil || *m.RequestID == "" {
		w.chainID, w.chain, w.chainError, w.chainIndex = "", []engine.Message{m}, "", 0
		if w.screen != screenChain {
			w.chainFrom = w.screen
		}
		w.screen = screenChain
		w.input, w.paletteIndex = "", 0
		w.scroll, w.listTop = 0, 0
		return
	}
	w.chainID = *m.RequestID
	if w.screen != screenChain {
		w.chainFrom = w.screen
	}
	w.screen = screenChain
	w.input, w.paletteIndex = "", 0
	w.scroll, w.listTop = 0, 0
	w.readChain(ctx, m.ID)
}

func (w *workspace) openMailbox(ctx context.Context, key string) {
	w.mailbox, w.peer = key, ""
	w.homeIndex = 0
	w.readHistory(ctx)
	w.open(ctx, screenHome)
}

func (w *workspace) refresh(ctx context.Context) {
	w.refreshedAt = time.Now()
	w.directoryError = ""
	w.config, w.configErr = map[string]string{}, ""
	if config, err := readConfig(); err != nil {
		w.configErr = err.Error()
	} else {
		w.config = config
	}
	w.readStatus(ctx)
	w.readIdentity(ctx)

	var agents []engine.Agent
	result, err := w.client.Agents(ctx)
	if err == nil {
		err = json.Unmarshal(result.Body, &agents)
	}
	if err != nil {
		w.directoryError = workspaceError(err)
		return
	}
	w.agents = agents
	for i, agent := range w.agents {
		if agent.ID == w.self.ID {
			w.agents[i] = w.self
			break
		}
	}
	if !slices.ContainsFunc(w.agents, func(agent engine.Agent) bool { return agent.ID == w.mailbox }) {
		w.mailbox = w.self.ID
		if w.mailbox == "" && len(w.agents) > 0 {
			w.mailbox = w.agents[0].ID
			if slices.ContainsFunc(w.agents, func(agent engine.Agent) bool { return agent.ID == "user" }) {
				w.mailbox = "user"
			}
		}
	}

	selected, _ := w.selectedMessage()
	w.readHistory(ctx)
	w.feed, w.phone = nil, nil
	if w.teamView() {
		w.readFeed(ctx)
	}
	if w.screen == screenChain {
		w.readChain(ctx, selected.ID)
	} else if w.screen == screenChat {
		rows := w.chatMessages()
		if i := slices.IndexFunc(rows, func(m engine.Message) bool { return m.ID == selected.ID }); i >= 0 {
			w.chatIndex = i
		}
	}
}

func (w *workspace) readIdentity(ctx context.Context) {
	w.self = engine.Agent{}
	if w.session.id == "" {
		if w.identityHint == "" {
			w.identityHint = "Сессия чата не задана. Доступен просмотр."
		}
		return
	}
	w.identityHint = ""
	result, err := w.client.CurrentAgent(ctx)
	if err == nil {
		err = json.Unmarshal(result.Body, &w.self)
	}
	if err != nil {
		w.self = engine.Agent{}
		var apiError *engine.Error
		if w.session.harness == ownerHarness {
			w.identityHint = "Сервер пока не принимает действия владельца: доступен просмотр."
		} else if errors.As(err, &apiError) && apiError.StatusCode == 404 {
			w.identityHint = "Сессия не зарегистрирована. / регистрация."
		} else {
			w.identityHint = workspaceError(err)
		}
	}
}

func (w *workspace) readHistory(ctx context.Context) {
	w.history, w.historyError = nil, ""
	if w.mailbox == "" {
		return
	}
	rows, err := readWorkspacePages(ctx, func(ctx context.Context, page engine.Page) (engine.Result, error) {
		return w.client.AgentMessages(ctx, w.mailbox, page)
	})
	if err != nil {
		w.historyError = workspaceError(err)
		return
	}
	w.history = rows
}

func (w *workspace) readChain(ctx context.Context, selected string) {
	if w.chainID == "" {
		return
	}
	w.chain, w.chainError = nil, ""
	rows, err := readWorkspacePages(ctx, func(ctx context.Context, page engine.Page) (engine.Result, error) {
		return w.client.RequestMessages(ctx, w.chainID, page)
	})
	if err != nil {
		w.chainError = workspaceError(err)
		return
	}
	w.chain = rows
	w.chainIndex = 0
	for i, row := range chainRows(rows) {
		if row.message.ID == selected {
			w.chainIndex = i
			break
		}
	}
}

func readWorkspacePages(ctx context.Context, load func(context.Context, engine.Page) (engine.Result, error)) ([]engine.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	page := engine.Page{Limit: 200}
	var rows []engine.Message
	seen := make(map[string]bool)
	for {
		result, err := load(ctx, page)
		if err != nil {
			return nil, err
		}
		var part engine.MessagePage
		if err := json.Unmarshal(result.Body, &part); err != nil {
			return nil, err
		}
		rows = append(rows, part.Messages...)
		if part.Next == "" {
			return rows, nil
		}
		if seen[part.Next] {
			return nil, errors.New("Сервер повторил курсор. Обновите список.")
		}
		seen[part.Next] = true
		page.After = part.Next
	}
}

func (w *workspace) navigate(delta int) {
	switch w.screen {
	case screenHome:
		w.homeIndex = clampIndex(w.homeIndex+delta, len(w.homeEntries()))
	case screenChat:
		w.chatIndex = clampIndex(w.chatIndex+delta, len(w.chatMessages()))
	case screenChain:
		w.chainIndex = clampIndex(w.chainIndex+delta, len(w.chain))
	case screenAgents:
		w.agentIndex = clampIndex(w.agentIndex+delta, len(w.agents))
	default:
		w.scroll = max(0, w.scroll+delta)
	}
}

func (w *workspace) canAct() bool {
	return w.directoryError == "" && w.self.ID != "" && w.mailbox == w.self.ID
}

func (w *workspace) selectedMessage() (engine.Message, bool) {
	switch w.screen {
	case screenChain:
		rows := chainRows(w.chain)
		if len(rows) == 0 {
			return engine.Message{}, false
		}
		return rows[clampIndex(w.chainIndex, len(rows))].message, true
	case screenChat:
		rows := w.chatMessages()
		if len(rows) == 0 {
			return engine.Message{}, false
		}
		return rows[clampIndex(w.chatIndex, len(rows))], true
	default:
		return engine.Message{}, false
	}
}

// chatMessages returns the open conversation in the order it happened.
func (w *workspace) chatMessages() []engine.Message {
	var rows []engine.Message
	for _, m := range w.history {
		if messagePeer(m, w.mailbox) == w.peer {
			rows = append(rows, m)
		}
	}
	return rows
}

func messageSender(m engine.Message) string {
	if m.From == "" {
		return m.Source
	}
	return m.From
}

func messagePeer(m engine.Message, mailbox string) string {
	if messageSender(m) == mailbox {
		return m.To
	}
	return messageSender(m)
}

func workspaceError(err error) string {
	var apiError *engine.Error
	if errors.As(err, &apiError) {
		switch apiError.StatusCode {
		case 404:
			return "Сессия, участник или сообщение не найдены."
		case 409:
			return "Действие конфликтует с текущим состоянием. Обновите данные."
		}
	}
	return oneLine(err.Error())
}

func clampIndex(index, count int) int { return max(0, min(index, count-1)) }
