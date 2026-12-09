package tui

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine/wire"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

// The owner writes as user from the window and as telegram from the phone.
const (
	ownerAgentKey    = "user"
	telegramAgentKey = "telegram"
)

func isOwnerKey(key string) bool { return key == ownerAgentKey || key == telegramAgentKey }

// readFeed reads the latest team traffic and what was sent to the owner's phone.
// The feed comes newest first and is kept in the order it happened.
func (w *workspace) readFeed(ctx context.Context) {
	w.feed, w.phone = nil, nil
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	page := engine.Page{Limit: 200}
	seen := make(map[string]bool)
	var feed []engine.Message
	for len(feed) < feedLimit {
		result, err := w.client.Feed(ctx, page)
		var part engine.MessagePage
		if err == nil {
			err = json.Unmarshal(result.Body, &part)
		}
		if err != nil {
			w.historyError = workspaceError(err)
			return
		}
		feed = append(feed, part.Messages...)
		if part.Next == "" || seen[part.Next] {
			break
		}
		seen[part.Next] = true
		page.After = part.Next
	}
	slices.Reverse(feed)
	w.feed = feed

	phone, err := readWorkspacePages(ctx, func(ctx context.Context, page engine.Page) (engine.Result, error) {
		return w.client.MessagesTo(ctx, telegramAgentKey, page)
	})
	if err != nil {
		w.historyError = workspaceError(err)
		return
	}
	w.phone = phone
}

// homeItem is one message that waits for the owner; reason says what it waits for.
type homeItem struct {
	message engine.Message
	reason  string
}

// waitingItems lists what waits for the owner, as user or telegram, newest first.
func (w *workspace) waitingItems() []homeItem {
	now := time.Now()
	var items []homeItem
	seen := make(map[string]bool)
	for _, rows := range [][]engine.Message{w.history, w.phone} {
		for _, m := range rows {
			owner := m.To
			if !isOwnerKey(owner) {
				owner = messageSender(m)
			}
			if !isOwnerKey(owner) {
				continue
			}
			reason := waitingReason(m, owner, now)
			// Telegram does not acknowledge; a reply that reached the phone needs nothing more.
			if owner == telegramAgentKey && reason == "waits for ACK" {
				reason = ""
			}
			if reason != "" && !seen[m.ID] {
				items = append(items, homeItem{message: m, reason: reason})
				seen[m.ID] = true
			}
		}
	}
	slices.SortFunc(items, func(a, b homeItem) int { return strings.Compare(sentAt(b.message), sentAt(a.message)) })
	return items
}

func (w *workspace) waitingCount() int { return len(w.waitingItems()) }

func waitingReason(m engine.Message, mailbox string, now time.Time) string {
	incoming := m.To == mailbox
	switch {
	case incoming && m.Type == wire.MessageRequest && m.RespondedAt == nil && m.ReceivedAt == nil:
		return "waits to be taken"
	case incoming && m.Type == wire.MessageRequest && m.RespondedAt == nil:
		return "waits for result"
	case incoming && m.Type == wire.MessageResponse && m.AckAt == nil:
		return "waits for ACK"
	case incoming:
		return ""
	case m.Type == wire.MessageRequest && m.RespondedAt == nil && m.TimeoutAt != nil:
		if deadline, err := time.Parse(time.RFC3339Nano, *m.TimeoutAt); err == nil && !deadline.After(now) {
			return "overdue"
		}
	}
	// An unknown outcome asks nothing of the owner: Claude deliveries report it
	// even when the message arrived. A rejection is worth a resend until the
	// receiver shows it got the message anyway.
	if m.DeliveryState != nil && *m.DeliveryState == "rejected" && m.ReceivedAt == nil && m.AckAt == nil {
		return "delivery rejected"
	}
	return ""
}

// requestRoot is one request as the owner follows it: the first message of a
// chain and when anything in the chain last happened.
type requestRoot struct {
	id      string
	root    engine.Message
	latest  string
	members int
}

// requestRoots lists the requests of the loaded feed, the most recently active first.
func (w *workspace) requestRoots() []requestRoot {
	byID := make(map[string]*requestRoot)
	var order []string
	for _, m := range w.feed {
		if m.RequestID == nil || *m.RequestID == "" {
			continue
		}
		id := *m.RequestID
		r, ok := byID[id]
		if !ok {
			r = &requestRoot{id: id, root: m}
			byID[id] = r
			order = append(order, id)
		}
		// The root has no parent; a chain cut by the feed limit keeps its oldest message.
		if m.ParentUID == nil && m.Type == wire.MessageRequest {
			r.root = m
		}
		r.latest = max(r.latest, sentAt(m))
		r.members++
	}
	roots := make([]requestRoot, 0, len(order))
	for _, id := range order {
		roots = append(roots, *byID[id])
	}
	slices.SortStableFunc(roots, func(a, b requestRoot) int { return strings.Compare(b.latest, a.latest) })
	return roots
}

// selectedChain is the selected request as a tree, in the order it happened.
func (w *workspace) selectedChain() []chainRow {
	if w.requestsTab.id == "" {
		return nil
	}
	var rows []engine.Message
	for _, m := range w.feed {
		if m.RequestID != nil && *m.RequestID == w.requestsTab.id {
			rows = append(rows, m)
		}
	}
	return chainRows(rows)
}

// agentMail is the selected agent's incoming or outgoing mail, newest first.
func (w *workspace) agentMail() []engine.Message {
	var rows []engine.Message
	for i := len(w.feed) - 1; i >= 0; i-- {
		m := w.feed[i]
		if (w.agentsTab.mailOut && messageSender(m) == w.agentsTab.key) || (!w.agentsTab.mailOut && m.To == w.agentsTab.key) {
			rows = append(rows, m)
		}
	}
	return rows
}

// requestState names where a request stands, with the colour of that state.
func requestState(m engine.Message, now time.Time) (string, string) {
	switch {
	case m.AckAt != nil:
		return "acknowledged", inkDim
	case m.RespondedAt != nil:
		return "has result", inkDone
	case m.TimeoutAt != nil && expired(*m.TimeoutAt, now):
		return "overdue", inkError
	case m.ReceivedAt != nil:
		return "in progress", inkWorking
	default:
		return "waits to be taken", inkWaiting
	}
}

// messageState names one chain node's state for the detail column.
func messageState(m engine.Message, now time.Time) (string, string) {
	switch m.Type {
	case wire.MessageSteer:
		return "steer", inkDim
	case wire.MessageResponse:
		if m.AckAt != nil {
			return "result · acknowledged", inkDim
		}
		return "result · waits for ACK", inkDone
	default:
		return requestState(m, now)
	}
}

func expired(at string, now time.Time) bool {
	deadline, err := time.Parse(time.RFC3339Nano, at)
	return err == nil && !deadline.After(now)
}

// previewText drops the Telegram markup that would show as raw symbols in a row.
func previewText(text string) string {
	return terminal.OneLine(strings.NewReplacer("<br>", " ", "**", "", "__", "").Replace(text))
}

// sentAt normalizes the timestamp so that string order is time order.
func sentAt(m engine.Message) string {
	t, err := time.Parse(time.RFC3339Nano, m.SentAt)
	if err != nil {
		return m.SentAt
	}
	return t.UTC().Format("2006-01-02T15:04:05.000000000")
}
