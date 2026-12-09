package tui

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

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/command"
	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// workspaceTab is one of the four tabs; forms and the first run are drawn over them.
type workspaceTab int

const (
	tabHome workspaceTab = iota
	tabRequests
	tabAgents
	tabSettings
)

var tabTitles = []string{"Home", "Requests", "Agents", "Settings"}

// settingsSection is one entry of the Settings list.
type settingsSection int

const (
	sectionServer settingsSection = iota
	sectionTelegram
	sectionLogs
	sectionTimeouts
	sectionHelp
)

var settingsTitles = []string{"Server", "Telegram", "Log", "Overdue", "Help"}

const (
	workspaceTick         = 2 * time.Second
	workspaceRefreshEvery = 10 * time.Second
	// feedLimit bounds the team traffic read on each refresh.
	feedLimit = 1000
)

// homeTab is the state of the Home tab.
type homeTab struct {
	index int
	top   int
}

// requestsTab is the state of the Requests tab: the list and the chain beside it.
type requestsTab struct {
	index      int
	id         string
	chainIndex int
	chainFocus bool
	top        int
	chainTop   int
}

// agentsTab is the state of the Agents tab: the list and the selected agent's mailbox.
type agentsTab struct {
	index     int
	key       string
	mailFocus bool
	mailOut   bool
	mailIndex int
	top       int
	mailTop   int
}

// settingsTab is the state of the Settings tab.
type settingsTab struct {
	section settingsSection
	focus   bool
	top     int
	// detailTop is the scroll of the section detail, scroll of the journal.
	detailTop int
	scroll    int
	restart   restartConfirm
}

type workspace struct {
	client       *engine.Client
	session      command.SessionIdentity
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

	homeTab     homeTab
	requestsTab requestsTab
	agentsTab   agentsTab
	settingsTab settingsTab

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

// Terminal modes of the window: the alternate screen, no cursor, mouse
// reporting and bracketed paste. screenLeave undoes them in reverse.
const (
	screenEnter = "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004h"
	screenLeave = "\x1b[?2004l\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l"
)

// RunWorkspace runs the window until the owner quits or ctx ends.
func RunWorkspace(ctx context.Context, in *os.File, out io.Writer) error {
	client, err := engine.New(home.LocalConnection(), 5*time.Second)
	if err != nil {
		return err
	}
	defer client.Close()

	w := workspace{client: client}
	w.resolveIdentity()

	previous, err := terminal.Command(in, "-g")
	if err != nil {
		return err
	}
	if _, err := terminal.Command(in, "raw", "-echo"); err != nil {
		return err
	}
	defer func() {
		terminal.Command(in, strings.TrimSpace(string(previous)))
		fmt.Fprint(out, screenLeave)
	}()
	fmt.Fprint(out, screenEnter+"Loading Arrow…")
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
		width, height := terminal.Size(in)
		w.draw(out, width, height)

		select {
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

// resolveIdentity decides whom the window acts as. The installation token
// stands for the user agent; without it the current session is used, and the
// reason a session cannot be used is kept as a hint.
func (w *workspace) resolveIdentity() {
	w.client.SetIdentity("", home.ClientVersion)

	session, problem := command.CurrentSession()
	if token := home.OwnerToken(); token != "" {
		session, problem = command.SessionIdentity{Harness: command.OwnerHarness, ID: token}, nil
	}

	switch {
	case problem != nil:
		w.identityHint = problem.Message
	case session.ID != "":
		key, problem := session.Header()
		if problem != nil {
			w.identityHint = problem.Message
			return
		}
		w.session = session
		w.client.SetIdentity(key, home.ClientVersion)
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
	w.requestsTab.chainFocus, w.agentsTab.mailFocus, w.settingsTab.focus = false, false, false
	w.settingsTab.restart = restartConfirm{}
	w.system.closeAsk = false
	if next == tabSettings {
		w.readSystem(ctx, true)
	}
}

// switchTab moves left or right along the tab bar, wrapping at the ends.
func (w *workspace) switchTab(ctx context.Context, delta int) {
	if w.telegram.busy() {
		w.notice = "Finish or cancel the Telegram setup first."
		return
	}
	count := len(tabTitles)
	w.openTab(ctx, workspaceTab((int(w.tab)+delta+count)%count))
}

// back leaves the detail for its list, then the tab for Home.
func (w *workspace) back(ctx context.Context) {
	switch {
	case w.settingsTab.restart.open:
		w.settingsTab.restart = restartConfirm{}
	case w.system.closeAsk:
		w.system.closeAsk = false
	case w.tab == tabSettings && w.settingsTab.section == sectionTelegram && w.telegram.step != telegramIdle:
		if w.telegram.step != telegramRestart {
			w.telegram = telegramFlow{}
		}
	case w.requestsTab.chainFocus:
		w.requestsTab.chainFocus = false
	case w.agentsTab.mailFocus:
		w.agentsTab.mailFocus = false
	case w.settingsTab.focus:
		w.settingsTab.focus = false
	case w.tab != tabHome:
		w.openTab(ctx, tabHome)
	}
}

func (w *workspace) refresh(ctx context.Context) {
	w.refreshedAt = time.Now()
	w.directoryError = ""
	w.config, w.configErr = map[string]string{}, ""
	if config, err := home.ReadConfig(); err != nil {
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
	for i, entry := range w.agents {
		if entry.ID == w.self.ID {
			w.agents[i] = w.self
			break
		}
	}
	w.mailbox = w.self.ID
	if w.mailbox == "" && slices.ContainsFunc(w.agents, func(entry engine.Agent) bool { return entry.ID == ownerAgentKey }) {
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
	if i := slices.IndexFunc(roots, func(r requestRoot) bool { return r.id == w.requestsTab.id }); i >= 0 {
		w.requestsTab.index = i
	} else {
		w.requestsTab.index = clampIndex(w.requestsTab.index, len(roots))
	}
	if len(roots) > 0 {
		w.requestsTab.id = roots[w.requestsTab.index].id
	}
	if i := slices.IndexFunc(w.agents, func(a engine.Agent) bool { return a.ID == w.agentsTab.key }); i >= 0 {
		w.agentsTab.index = i
	} else {
		w.agentsTab.index = clampIndex(w.agentsTab.index, len(w.agents))
	}
	if len(w.agents) > 0 {
		w.agentsTab.key = w.agents[w.agentsTab.index].ID
	}
}

func (w *workspace) readIdentity(ctx context.Context) {
	w.self = engine.Agent{}
	if w.session.ID == "" {
		if w.identityHint == "" {
			w.identityHint = "No session set: view only."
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
		if errors.As(err, &apiError) && apiError.StatusCode == 404 {
			w.identityHint = "The session is not registered: view only."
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
			return nil, errors.New("The server repeated the cursor. Refresh the list.")
		}
		seen[part.Next] = true
		page.After = part.Next
	}
}

// move changes the selection in the focused list of the current tab.
func (w *workspace) move(delta int) {
	switch w.tab {
	case tabHome:
		w.homeTab.index = clampIndex(w.homeTab.index+delta, len(w.waitingItems()))
	case tabRequests:
		if w.requestsTab.chainFocus {
			w.requestsTab.chainIndex = clampIndex(w.requestsTab.chainIndex+delta, len(w.selectedChain()))
			return
		}
		roots := w.requestRoots()
		w.requestsTab.index = clampIndex(w.requestsTab.index+delta, len(roots))
		if len(roots) > 0 {
			w.requestsTab.id = roots[w.requestsTab.index].id
		}
		w.requestsTab.chainIndex, w.requestsTab.chainTop = 0, 0
	case tabAgents:
		if w.agentsTab.mailFocus {
			w.agentsTab.mailIndex = clampIndex(w.agentsTab.mailIndex+delta, len(w.agentMail()))
			return
		}
		w.agentsTab.index = clampIndex(w.agentsTab.index+delta, len(w.agents))
		if len(w.agents) > 0 {
			w.agentsTab.key = w.agents[w.agentsTab.index].ID
		}
		w.agentsTab.mailIndex, w.agentsTab.mailTop = 0, 0
	case tabSettings:
		if w.settingsTab.focus && w.settingsTab.section == sectionTimeouts {
			w.system.overdueIndex = clampIndex(w.system.overdueIndex+delta, len(w.system.timeouts))
			w.system.closeAsk = false
			return
		}
		if w.settingsTab.focus {
			w.settingsTab.scroll = max(0, w.settingsTab.scroll-delta)
			return
		}
		w.settingsTab.section = settingsSection(clampIndex(int(w.settingsTab.section)+delta, len(settingsTitles)))
		w.settingsTab.scroll, w.settingsTab.detailTop = 0, 0
		w.settingsTab.restart = restartConfirm{}
	}
}

func (w *workspace) canAct() bool {
	return w.directoryError == "" && w.self.ID != "" && w.mailbox == w.self.ID
}

// selectedMessage is the message the main action applies to: a chain node in focus.
func (w *workspace) selectedMessage() (engine.Message, bool) {
	if w.tab != tabRequests || !w.requestsTab.chainFocus {
		return engine.Message{}, false
	}
	rows := w.selectedChain()
	if len(rows) == 0 {
		return engine.Message{}, false
	}
	return rows[clampIndex(w.requestsTab.chainIndex, len(rows))].message, true
}

// openRequest shows a message inside its request on the Requests tab.
func (w *workspace) openRequest(ctx context.Context, m engine.Message) {
	if m.RequestID == nil || *m.RequestID == "" {
		w.notice = "This is a steer outside a request: its text is in the agent mailbox."
		return
	}
	w.openTab(ctx, tabRequests)
	w.requestsTab.id = *m.RequestID
	roots := w.requestRoots()
	if i := slices.IndexFunc(roots, func(r requestRoot) bool { return r.id == w.requestsTab.id }); i >= 0 {
		w.requestsTab.index = i
	}
	w.requestsTab.chainFocus, w.requestsTab.chainIndex, w.requestsTab.chainTop = true, 0, 0
	for i, row := range w.selectedChain() {
		if row.message.ID == m.ID {
			w.requestsTab.chainIndex = i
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
			return "The server did not allow this action."
		case 404:
			return "The session, participant or message was not found."
		case 409:
			return "The action conflicts with the current state. Refresh the data."
		}
	}
	return terminal.OneLine(err.Error())
}

func clampIndex(index, count int) int { return max(0, min(index, count-1)) }
