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

// workspaceTab is one of the four tabs; forms and the first run are drawn over them.
type workspaceTab int

const (
	tabHome workspaceTab = iota
	tabRequests
	tabAgents
	tabSettings
)

var tabTitles = []string{"Главная", "Поручения", "Агенты", "Настройки"}

// settingsSection is one entry of the Settings list.
type settingsSection int

const (
	sectionServer settingsSection = iota
	sectionTelegram
	sectionLogs
	sectionTimeouts
	sectionHelp
)

var settingsTitles = []string{"Сервер", "Telegram", "Журнал", "Просроченные", "Справка"}

// ownerHarness marks the installation owner, who acts from the window as user.
const ownerHarness = "owner"

const (
	workspaceTick         = 2 * time.Second
	workspaceRefreshEvery = 10 * time.Second
	// feedLimit bounds the team traffic read on each refresh.
	feedLimit = 1000
)

type workspace struct {
	client       *engine.Client
	session      sessionIdentity
	self         engine.Agent
	identityHint string

	tab     workspaceTab
	agents  []engine.Agent
	mailbox string
	// history is the owner's mailbox, phone what was sent to the owner's phone,
	// feed the whole team's traffic in the order it happened.
	history []engine.Message
	phone   []engine.Message
	feed    []engine.Message

	homeIndex int
	homeTop   int

	requestIndex int
	requestID    string
	chainIndex   int
	chainFocus   bool
	requestTop   int
	chainTop     int

	agentIndex int
	agentKey   string
	mailFocus  bool
	mailOut    bool
	mailIndex  int
	agentTop   int
	mailTop    int

	section       settingsSection
	settingsFocus bool
	settingsTop   int
	detailTop     int
	scroll        int
	restart       restartConfirm

	bodyPage int
	// narrow is set by the last draw: the tab then shows one column at a time.
	narrow    bool
	input     string
	form      *workspaceForm
	onboard   *onboarding
	notice    string
	system    systemState
	telegram  telegramFlow
	config    map[string]string
	status    *engine.Status
	configErr string
	quit      bool

	directoryError string
	historyError   string
	refreshedAt    time.Time
}

func runWorkspace(ctx context.Context, in *os.File, out io.Writer) error {
	client, err := engine.New(localConnection(), 5*time.Second)
	if err != nil {
		return err
	}
	defer client.Close()

	w := workspace{client: client}
	client.SetIdentity("", clientVersion)
	session, problem := currentSession()
	// The window belongs to the owner: the installation token stands for user.
	if token := ownerToken(); token != "" {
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
	// The first run checks the installation and offers Telegram once per launch
	// until a bot is connected.
	if w.configErr == "" && !w.telegramConnected() {
		w.startOnboarding()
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

// tick keeps the window current without moving the selection.
func (w *workspace) tick(ctx context.Context) {
	w.telegramTick(ctx)
	if w.form != nil {
		return
	}
	if w.tab == tabSettings {
		w.readSystem(ctx, false)
	}
	if time.Since(w.refreshedAt) >= workspaceRefreshEvery {
		w.refresh(ctx)
	}
}

func (w *workspace) openTab(ctx context.Context, next workspaceTab) {
	w.tab = next
	w.chainFocus, w.mailFocus, w.settingsFocus = false, false, false
	w.restart = restartConfirm{}
	if next == tabSettings {
		w.readSystem(ctx, true)
	}
}

// switchTab moves left or right along the tab bar, wrapping at the ends.
func (w *workspace) switchTab(ctx context.Context, delta int) {
	if w.telegram.busy() {
		w.notice = "Сначала завершите или отмените подключение Telegram."
		return
	}
	count := len(tabTitles)
	w.openTab(ctx, workspaceTab((int(w.tab)+delta+count)%count))
}

// back leaves the detail for its list, then the tab for Home.
func (w *workspace) back(ctx context.Context) {
	switch {
	case w.restart.open:
		w.restart = restartConfirm{}
	case w.tab == tabSettings && w.section == sectionTelegram && w.telegram.step != telegramIdle:
		if w.telegram.step != telegramRestart {
			w.telegram = telegramFlow{}
		}
	case w.chainFocus:
		w.chainFocus = false
	case w.mailFocus:
		w.mailFocus = false
	case w.settingsFocus:
		w.settingsFocus = false
	case w.tab != tabHome:
		w.openTab(ctx, tabHome)
	}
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
	// The window reads the full registry as the owner and falls back to the
	// public one (address and role) when the engine refuses or is older.
	result, err := w.client.OwnerAgents(ctx)
	if err == nil {
		err = json.Unmarshal(result.Body, &agents)
	}
	if err != nil {
		agents = nil
		result, err = w.client.Agents(ctx)
		if err == nil {
			err = json.Unmarshal(result.Body, &agents)
		}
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
	w.mailbox = w.self.ID
	if w.mailbox == "" && slices.ContainsFunc(w.agents, func(agent engine.Agent) bool { return agent.ID == ownerAgentKey }) {
		w.mailbox = ownerAgentKey
	}

	w.historyError = ""
	w.readHistory(ctx)
	w.readFeed(ctx)
	w.keepSelection()
}

// keepSelection follows the selected request and agent by key, not by position,
// so new traffic does not move what the owner is reading.
func (w *workspace) keepSelection() {
	roots := w.requestRoots()
	if i := slices.IndexFunc(roots, func(r requestRoot) bool { return r.id == w.requestID }); i >= 0 {
		w.requestIndex = i
	} else {
		w.requestIndex = clampIndex(w.requestIndex, len(roots))
	}
	if len(roots) > 0 {
		w.requestID = roots[w.requestIndex].id
	}
	if i := slices.IndexFunc(w.agents, func(a engine.Agent) bool { return a.ID == w.agentKey }); i >= 0 {
		w.agentIndex = i
	} else {
		w.agentIndex = clampIndex(w.agentIndex, len(w.agents))
	}
	if len(w.agents) > 0 {
		w.agentKey = w.agents[w.agentIndex].ID
	}
}

func (w *workspace) readIdentity(ctx context.Context) {
	w.self = engine.Agent{}
	if w.session.id == "" {
		if w.identityHint == "" {
			w.identityHint = "Сессия не задана: доступен только просмотр."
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
			w.identityHint = "Сессия не зарегистрирована: доступен только просмотр."
		} else {
			w.identityHint = workspaceError(err)
		}
	}
}

func (w *workspace) readHistory(ctx context.Context) {
	w.history = nil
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

// move changes the selection in the focused list of the current tab.
func (w *workspace) move(delta int) {
	switch w.tab {
	case tabHome:
		w.homeIndex = clampIndex(w.homeIndex+delta, len(w.waitingItems()))
	case tabRequests:
		if w.chainFocus {
			w.chainIndex = clampIndex(w.chainIndex+delta, len(w.selectedChain()))
			return
		}
		roots := w.requestRoots()
		w.requestIndex = clampIndex(w.requestIndex+delta, len(roots))
		if len(roots) > 0 {
			w.requestID = roots[w.requestIndex].id
		}
		w.chainIndex, w.chainTop = 0, 0
	case tabAgents:
		if w.mailFocus {
			w.mailIndex = clampIndex(w.mailIndex+delta, len(w.agentMail()))
			return
		}
		w.agentIndex = clampIndex(w.agentIndex+delta, len(w.agents))
		if len(w.agents) > 0 {
			w.agentKey = w.agents[w.agentIndex].ID
		}
		w.mailIndex, w.mailTop = 0, 0
	case tabSettings:
		if w.settingsFocus {
			w.scroll = max(0, w.scroll-delta)
			return
		}
		w.section = settingsSection(clampIndex(int(w.section)+delta, len(settingsTitles)))
		w.scroll, w.detailTop = 0, 0
		w.restart = restartConfirm{}
	}
}

func (w *workspace) canAct() bool {
	return w.directoryError == "" && w.self.ID != "" && w.mailbox == w.self.ID
}

// selectedMessage is the message the main action applies to: a chain node in focus.
func (w *workspace) selectedMessage() (engine.Message, bool) {
	if w.tab != tabRequests || !w.chainFocus {
		return engine.Message{}, false
	}
	rows := w.selectedChain()
	if len(rows) == 0 {
		return engine.Message{}, false
	}
	return rows[clampIndex(w.chainIndex, len(rows))].message, true
}

// openRequest shows a message inside its request on the Requests tab.
func (w *workspace) openRequest(ctx context.Context, m engine.Message) {
	if m.RequestID == nil || *m.RequestID == "" {
		w.notice = "Это записка вне поручения: её текст виден в почте агента."
		return
	}
	w.openTab(ctx, tabRequests)
	w.requestID = *m.RequestID
	roots := w.requestRoots()
	if i := slices.IndexFunc(roots, func(r requestRoot) bool { return r.id == w.requestID }); i >= 0 {
		w.requestIndex = i
	}
	w.chainFocus, w.chainIndex, w.chainTop = true, 0, 0
	for i, row := range w.selectedChain() {
		if row.message.ID == m.ID {
			w.chainIndex = i
		}
	}
}

func messageSender(m engine.Message) string {
	if m.From == "" {
		return m.Source
	}
	return m.From
}

func workspaceError(err error) string {
	var apiError *engine.Error
	if errors.As(err, &apiError) {
		switch apiError.StatusCode {
		case 403:
			return "Сервер не разрешил это действие."
		case 404:
			return "Сессия, участник или сообщение не найдены."
		case 409:
			return "Действие конфликтует с текущим состоянием. Обновите данные."
		}
	}
	return oneLine(err.Error())
}

func clampIndex(index, count int) int { return max(0, min(index, count-1)) }
