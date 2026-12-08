package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

// The owner writes as user from the window and as telegram from the phone, so
// the owner's Home lists the whole team's traffic, not one mailbox.
const (
	ownerAgentKey    = "user"
	telegramAgentKey = "telegram"
	teamRecent       = 12
)

func isOwnerKey(key string) bool { return key == ownerAgentKey || key == telegramAgentKey }

func (w *workspace) teamView() bool { return w.mailbox == ownerAgentKey }

// readFeed reads the latest team messages from one feed page, and what was
// sent to the owner's phone; the owner's own mailbox is the regular history.
func (w *workspace) readFeed(ctx context.Context) {
	result, err := w.client.Feed(ctx, engine.Page{Limit: teamRecent})
	if err == nil {
		var page engine.MessagePage
		if err = json.Unmarshal(result.Body, &page); err == nil {
			w.feed = page.Messages
		}
	}
	if err != nil {
		w.historyError = workspaceError(err)
		return
	}

	phone, err := readWorkspacePages(ctx, func(ctx context.Context, page engine.Page) (engine.Result, error) {
		return w.client.MessagesTo(ctx, telegramAgentKey, page)
	})
	if err != nil {
		w.historyError = workspaceError(err)
		return
	}
	w.phone = phone
}

// teamItems lists what waits for the owner, as user or telegram, then the
// latest messages of the whole team.
func (w *workspace) teamItems() []homeItem {
	now := time.Now()
	var items []homeItem
	seen := make(map[string]bool)
	for _, rows := range [][]engine.Message{w.history, w.phone} {
		for _, m := range rows {
			owner := m.To
			if !isOwnerKey(owner) {
				owner = messageSender(m)
			}
			reason := waitingReason(m, owner, now)
			// Telegram does not acknowledge; a reply that reached the phone needs nothing more.
			if owner == telegramAgentKey && reason == "ждёт ACK" {
				reason = ""
			}
			if reason != "" && !seen[m.ID] {
				items = append(items, homeItem{peer: teamRoute(m), message: m, reason: reason})
				seen[m.ID] = true
			}
		}
	}
	slices.SortFunc(items, func(a, b homeItem) int { return strings.Compare(sentAt(b.message), sentAt(a.message)) })

	for _, m := range w.feed {
		if !seen[m.ID] {
			items = append(items, homeItem{peer: teamRoute(m), message: m})
		}
	}
	return items
}

func (w *workspace) teamWaiting() int {
	return len(slices.DeleteFunc(w.teamItems(), func(item homeItem) bool { return item.reason == "" }))
}

// previewText drops the Telegram markup that would show as raw symbols in a row.
func previewText(text string) string {
	return oneLine(strings.NewReplacer("<br>", " ", "**", "", "__", "").Replace(text))
}

func teamRoute(m engine.Message) string {
	return messageSender(m) + " → " + m.To
}

// sentAt normalizes the timestamp so that string order is time order.
func sentAt(m engine.Message) string {
	t, err := time.Parse(time.RFC3339Nano, m.SentAt)
	if err != nil {
		return m.SentAt
	}
	return t.UTC().Format("2006-01-02T15:04:05.000000000")
}
