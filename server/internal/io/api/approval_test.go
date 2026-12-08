package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/app/worker"
	telegramclient "github.com/doxanocap/arrow/server/internal/clients/telegram"
	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/service/agents"
	agentcontracts "github.com/doxanocap/arrow/server/internal/domain/service/agents/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/messages"
	"github.com/doxanocap/arrow/server/internal/domain/service/providers"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
	"github.com/doxanocap/arrow/server/internal/domain/service/status"
	agentcontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/agents"
	messagecontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/messages"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	statuscontroller "github.com/doxanocap/arrow/server/internal/io/api/controllers/status"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	sqlitepkg "github.com/doxanocap/arrow/server/internal/pkg/sqlite"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
	sqliterepo "github.com/doxanocap/arrow/server/internal/repo/sqlite"
)

const (
	approvalAPI           = "/api/v1/private"
	approvalMaster        = string(types.MasterAgentKey)
	approvalMasterAgent   = string(types.CodexAgentKey)
	approvalRequester     = "qa-requester"
	approvalTaskAuthor    = "qa-task-author"
	approvalOwnerID       = 77
	approvalQuestionID    = 101
	approvalOwnerReplyID  = 102
	approvalTelegramToken = "approval-fixture"
	approvalOwnerToken    = "owner-token-fixture-0123456789abcdef"
)

func TestOwnerWindow(t *testing.T) {
	t.Run("owner= с токеном установки действует как user", func(t *testing.T) {
		flow := newApprovalFlow(t, "")

		var me models.Agent
		flow.requestAs(t, http.MethodGet, approvalAPI+"/agents/me", "owner="+approvalOwnerToken, nil, http.StatusOK, &me)

		if me.Key != types.UserAgentKey {
			t.Fatalf("agent_key = %s, want user", me.Key)
		}
	})

	t.Run("owner= с чужим токеном отклоняется", func(t *testing.T) {
		flow := newApprovalFlow(t, "")

		flow.requestAs(t, http.MethodGet, approvalAPI+"/agents/me", "owner=wrong", nil, http.StatusBadRequest, nil)
	})

	t.Run("поручение владельцу видно в окне и принимается", func(t *testing.T) {
		flow := newApprovalFlow(t, "")
		flow.register(t, approvalRequester)
		owner := "owner=" + approvalOwnerToken

		task := flow.send(t, approvalRequester, string(types.UserAgentKey), "Подтверди выкладку", uuid.Nil)
		flow.dispatch(t)

		var inbox models.MessagePage
		flow.requestAs(t, http.MethodGet, approvalAPI+"/messages/inbox", owner, nil, http.StatusOK, &inbox)
		if !lo.ContainsBy(inbox.Messages, func(message models.Message) bool { return message.ID == *task.ID }) {
			t.Fatalf("owner inbox lacks request %s: %+v", *task.ID, inbox.Messages)
		}
		flow.requestAs(t, http.MethodPost, approvalAPI+"/messages/"+task.ID.String()+"/take", owner, nil, http.StatusNoContent, nil)
	})
}

func TestSendWakesDispatch(t *testing.T) {
	flow := newApprovalFlow(t, "")
	flow.register(t, approvalTaskAuthor)
	flow.register(t, approvalRequester)

	flow.send(t, approvalTaskAuthor, approvalRequester, "Срочно", uuid.Nil)

	select {
	case <-flow.signal:
	default:
		t.Fatal("send did not wake message_dispatch")
	}
}

func TestTeamFeed(t *testing.T) {
	flow := newApprovalFlow(t, "")
	flow.register(t, approvalTaskAuthor)
	flow.register(t, approvalRequester)
	first := flow.send(t, approvalTaskAuthor, approvalRequester, "Первое", uuid.Nil)
	second := flow.send(t, approvalRequester, approvalTaskAuthor, "Второе", uuid.Nil)
	third := flow.send(t, approvalTaskAuthor, string(types.UserAgentKey), "Третье", uuid.Nil)

	var page models.MessagePage
	flow.request(t, http.MethodGet, "/api/v1/messages?limit=2", "", nil, http.StatusOK, &page)

	got := lo.Map(page.Messages, func(message models.Message, _ int) uuid.UUID { return message.ID })
	if len(got) != 2 || got[0] != *third.ID || got[1] != *second.ID || page.Next == "" {
		t.Fatalf("first feed page = %v next=%q, want third, second and a cursor", got, page.Next)
	}
	if lo.FromPtr(page.Messages[0].From) != approvalTaskAuthor || lo.FromPtr(page.Messages[0].To) != types.UserAgentKey {
		t.Fatalf("feed message lacks author or recipient: %+v", page.Messages[0])
	}

	flow.request(t, http.MethodGet, "/api/v1/messages?limit=2&after="+page.Next, "", nil, http.StatusOK, &page)

	if len(page.Messages) != 1 || page.Messages[0].ID != *first.ID || page.Next != "" {
		t.Fatalf("second feed page = %+v next=%q, want only first", page.Messages, page.Next)
	}
}

func TestOperatorStuckRequest(t *testing.T) {
	owner := "owner=" + approvalOwnerToken
	stuck := func(t *testing.T) (approvalFlow, models.SendRecipientResult) {
		flow := newApprovalFlow(t, "")
		flow.register(t, approvalTaskAuthor)
		flow.register(t, approvalRequester)
		task := flow.send(t, approvalTaskAuthor, approvalRequester, "Первое поручение", uuid.Nil)
		flow.dispatch(t)
		return flow, task
	}
	path := func(task models.SendRecipientResult, action string) string {
		return approvalAPI + "/messages/" + task.ID.String() + "/" + action
	}

	t.Run("просроченное поручение не блокирует следующее", func(t *testing.T) {
		flow := newApprovalFlow(t, "")
		flow.register(t, approvalTaskAuthor)
		flow.register(t, approvalRequester)
		var sent models.SendResult
		flow.request(t, http.MethodPost, approvalAPI+"/messages/send", approvalTaskAuthor, map[string]any{
			"to":              []string{approvalRequester},
			"text":            "Поручение со сроком",
			"timeout_seconds": 1,
		}, http.StatusOK, &sent)
		flow.dispatch(t)
		next := flow.send(t, approvalTaskAuthor, approvalRequester, "Следующее поручение", uuid.Nil)

		flow.dispatch(t)
		if len(flow.codex.notices) != 1 {
			t.Fatalf("next request was delivered before the timeout")
		}
		time.Sleep(1100 * time.Millisecond)
		flow.dispatch(t)

		if len(flow.codex.notices) != 2 || !strings.Contains(flow.codex.notices[1].text, next.ID.String()) {
			t.Fatalf("next request was not delivered after the timeout: %+v", flow.codex.notices)
		}
		stored := flow.inboxByID(t, approvalRequester, *next.ID)
		if stored.TimeoutAt == nil || !stored.TimeoutAt.Equal(stored.SentAt.Add(10*time.Minute)) {
			t.Fatalf("request without timeout_seconds has timeout_at %v, want sent_at + 10m", stored.TimeoutAt)
		}
		var overdue models.MessagePage
		flow.request(t, http.MethodGet, "/api/v1/timeouts", "", nil, http.StatusOK, &overdue)
		if !lo.ContainsBy(overdue.Messages, func(message models.Message) bool { return message.ID == *sent.Results[0].ID }) {
			t.Fatalf("overdue request is missing from timeouts")
		}
	})

	t.Run("закрыть снимает блокировку следующего поручения", func(t *testing.T) {
		flow, task := stuck(t)
		next := flow.send(t, approvalTaskAuthor, approvalRequester, "Второе поручение", uuid.Nil)
		flow.dispatch(t)
		if len(flow.codex.notices) != 1 {
			t.Fatalf("second request was delivered while the first was active")
		}

		flow.requestAs(t, http.MethodPost, path(task, "close"), owner, nil, http.StatusNoContent, nil)
		flow.dispatch(t)

		if len(flow.codex.notices) != 2 || !strings.Contains(flow.codex.notices[1].text, next.ID.String()) {
			t.Fatalf("second request was not delivered after close: %+v", flow.codex.notices)
		}
		flow.requestAs(t, http.MethodPost, path(task, "close"), owner, nil, http.StatusConflict, nil)
	})

	t.Run("агенту закрытие запрещено", func(t *testing.T) {
		flow, task := stuck(t)

		flow.request(t, http.MethodPost, path(task, "close"), approvalTaskAuthor, nil, http.StatusForbidden, nil)
	})
}

func TestFailedDeliveryMovesBack(t *testing.T) {
	flow := newApprovalFlow(t, "")
	flow.register(t, approvalTaskAuthor)
	flow.register(t, approvalRequester)
	flow.codex.fail = types.AgentKey(approvalRequester)
	flow.send(t, approvalTaskAuthor, approvalRequester, "Закрытой сессии", uuid.Nil)
	next := flow.send(t, approvalRequester, approvalTaskAuthor, "Открытой сессии", uuid.Nil)

	if err := flow.delivery.Dispatch(t.Context()); err == nil {
		t.Fatal("failed delivery returned no error")
	}
	flow.dispatch(t)

	if len(flow.codex.notices) != 1 || !strings.Contains(flow.codex.notices[0].text, next.ID.String()) {
		t.Fatalf("failed message blocked the next one: %+v", flow.codex.notices)
	}
}

func TestApprovalThroughMaster(t *testing.T) {
	for _, decision := range []struct {
		name string
		text string
	}{
		{name: "approved", text: "Разрешаю проверить тестовый счётчик"},
		{name: "denied", text: "Не разрешаю проверять тестовый счётчик"},
	} {
		t.Run(decision.name, func(t *testing.T) {
			flow := newApprovalFlow(t, decision.text)
			flow.register(t, approvalTaskAuthor)
			flow.register(t, approvalRequester)

			task := flow.send(t, approvalTaskAuthor, approvalRequester, "Проверь тестовый сценарий", uuid.Nil)
			if task.RequestID == nil || *task.RequestID == "" {
				t.Fatal("root request has no request_id")
			}
			flow.dispatch(t)
			flow.request(t, http.MethodPost, approvalAPI+"/messages/"+task.ID.String()+"/take", approvalRequester, nil, http.StatusNoContent, nil)

			const question = "Можно проверить тестовый счётчик?"
			ask := flow.send(t, approvalRequester, approvalMaster, question, *task.ID)
			flow.dispatch(t)
			flow.codex.expectSteer(t, approvalRequester, approvalMasterAgent, *ask.ID, question)

			outbound := flow.send(t, approvalMaster, "telegram", question, *ask.ID)
			flow.dispatch(t)
			select {
			case sent := <-flow.telegramSent:
				if sent.ChatID != approvalOwnerID || !strings.Contains(sent.RichMessage.Markdown, question) || sent.ReplyParameters != nil {
					t.Fatalf("expected a standalone question to the Telegram owner, got %+v", sent)
				}
			default:
				t.Fatal("approval question was not sent to Telegram")
			}

			if err := flow.providers.PollTelegram(t.Context()); err != nil {
				t.Fatalf("poll the owner's Reply: %v", err)
			}
			flow.dispatch(t)
			incoming := flow.inboxByParent(t, approvalMaster, *outbound.ID)
			flow.codex.expectSteer(t, "telegram", approvalMasterAgent, incoming.ID, decision.text)
			if incoming.DeliveryState != string(types.DeliveryQueued) {
				t.Fatalf("owner's decision delivery state = %q", incoming.DeliveryState)
			}

			relay := flow.send(t, approvalMaster, approvalRequester, decision.text, incoming.ID)
			flow.dispatch(t)
			flow.codex.expectSteer(t, approvalMasterAgent, approvalRequester, *relay.ID, decision.text)
			storedDecision := flow.inboxByID(t, approvalRequester, *relay.ID)
			if storedDecision.DeliveryState != string(types.DeliveryQueued) {
				t.Fatalf("relayed decision delivery state = %q", storedDecision.DeliveryState)
			}

			storedTask := flow.inboxByID(t, approvalRequester, *task.ID)
			if storedTask.ReceivedAt == nil || storedTask.RespondedAt != nil || storedTask.ResponseID != nil {
				t.Fatalf("original task should remain taken and open, got %+v", storedTask)
			}
			if len(flow.codex.notices) != 4 || len(flow.telegramSent) != 0 {
				t.Fatalf("unexpected extra delivery: %d Codex notices, %d extra Telegram messages", len(flow.codex.notices), len(flow.telegramSent))
			}
		})
	}
}

type approvalFlow struct {
	router       http.Handler
	providers    *providers.Service
	delivery     *resolver.Service
	signal       <-chan struct{}
	codex        *approvalCodex
	telegramSent <-chan approvalTelegramMessage
}

func newApprovalFlow(t *testing.T, decision string) approvalFlow {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("DEPLOY_STATE", dir)
	t.Setenv("TEMPLATES_PATH", filepath.Join("..", "..", "..", "templates.yaml"))

	template, err := templates.InitTemplate()
	if err != nil {
		t.Fatalf("load Arrow templates: %v", err)
	}
	pool, err := sqlitepkg.Open(t.Context(), filepath.Join(dir, "approval.db"))
	if err != nil {
		t.Fatalf("open temporary SQLite: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	telegram, sent := newApprovalTelegram(t, decision)
	cfg := config.Telegram{
		Host:           telegram.URL,
		Token:          approvalTelegramToken,
		OwnerID:        approvalOwnerID,
		PollTimeout:    time.Second,
		RequestTimeout: 3 * time.Second,
		Master:         types.CodexAgentKey,
	}
	client, err := telegramclient.New(cfg)
	if err != nil {
		t.Fatalf("create Telegram client: %v", err)
	}

	repo := sqliterepo.New(pool)
	codex := &approvalCodex{}
	agentService := agents.NewService(&repo, map[types.Harness]agentcontracts.SessionClient{types.HarnessCodex: codex})
	agentService.PrepareBuiltins(t.Context())
	if err := agentService.BuiltinErr(types.CodexAgentKey); err != nil {
		t.Fatalf("prepare arrow-codex: %v", err)
	}
	delivery := resolver.NewService(&repo, codex, client, cfg, template, nil)
	integration := providers.NewService(&repo, client, delivery, nil, agentService, cfg)
	messageService := messages.NewService(&repo, delivery)
	router := NewServer("127.0.0.1", 0).SetupRoutes(
		agentcontroller.New(agentService),
		messagecontroller.New(messageService),
		statuscontroller.New(status.NewService(agentService, worker.NewWorker(time.Second), cfg)),
		integration,
		agentService,
		approvalOwnerToken,
	)
	return approvalFlow{router: router.srv, providers: integration, delivery: delivery, signal: delivery.ReceiveSignal(), codex: codex, telegramSent: sent}
}

func (f approvalFlow) register(t *testing.T, agent string) {
	t.Helper()

	f.request(t, http.MethodPost, approvalAPI+"/agents", "", map[string]string{
		"agent_key":  agent,
		"session_id": agent,
		"harness":    "codex",
		"role":       "qa",
		"cwd":        t.TempDir(),
	}, http.StatusCreated, nil)
}

func (f approvalFlow) send(t *testing.T, from, to, text string, parent uuid.UUID) models.SendRecipientResult {
	t.Helper()

	body := map[string]any{"to": []string{to}, "text": text}
	if parent != uuid.Nil {
		body["steer"] = true
		body["parent_uid"] = parent
	}
	var out models.SendResult
	f.request(t, http.MethodPost, approvalAPI+"/messages/send", from, body, http.StatusOK, &out)
	if len(out.Results) != 1 || out.Results[0].ID == nil || out.Results[0].Error != "" {
		t.Fatalf("send from %s to %s did not store a message: %+v", from, to, out.Results)
	}
	return out.Results[0]
}

func (f approvalFlow) dispatch(t *testing.T) {
	t.Helper()

	if err := f.delivery.Dispatch(t.Context()); err != nil {
		t.Fatalf("dispatch inbox: %v", err)
	}
}

func (f approvalFlow) inboxByID(t *testing.T, agent string, id uuid.UUID) models.Message {
	t.Helper()

	return f.inboxMessage(t, agent, func(message models.Message) bool { return message.ID == id })
}

func (f approvalFlow) inboxByParent(t *testing.T, agent string, parent uuid.UUID) models.Message {
	t.Helper()

	return f.inboxMessage(t, agent, func(message models.Message) bool { return lo.FromPtr(message.ParentUID) == parent })
}

func (f approvalFlow) inboxMessage(t *testing.T, agent string, matches func(models.Message) bool) models.Message {
	t.Helper()

	var inbox models.MessagePage
	f.request(t, http.MethodGet, approvalAPI+"/messages/inbox", agent, nil, http.StatusOK, &inbox)
	for _, message := range inbox.Messages {
		if matches(message) {
			return message
		}
	}
	t.Fatalf("expected message missing from %s inbox", agent)
	return models.Message{}
}

func (f approvalFlow) request(t *testing.T, method, path, session string, body any, status int, out any) {
	t.Helper()

	if session != "" {
		session = "codex=" + session
	}
	f.requestAs(t, method, path, session, body, status, out)
}

func (f approvalFlow) requestAs(t *testing.T, method, path, sessionKey string, body any, status int, out any) {
	t.Helper()

	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(encoded))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if sessionKey != "" {
		request.Header.Set("X-Session-Key", sessionKey)
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s status = %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
			t.Fatalf("decode %s %s: %v", method, path, err)
		}
	}
}

type approvalCodex struct {
	notices []approvalNotice
	// fail rejects every delivery to this agent.
	fail types.AgentKey
}

type approvalNotice struct {
	to   types.AgentKey
	text string
}

func (*approvalCodex) PrepareSession(_ context.Context, session *string, _ string) (string, error) {
	if session != nil {
		return *session, nil
	}
	return approvalMaster, nil
}

func (*approvalCodex) Available() bool { return true }

func (c *approvalCodex) Notify(_ context.Context, recipient entity.Agent, text string) (entity.DeliveryResult, error) {
	if recipient.Key() == c.fail {
		return entity.DeliveryResult{Status: types.DeliveryRejected}, errors.New("session is closed")
	}
	c.notices = append(c.notices, approvalNotice{to: recipient.Key(), text: text})
	return entity.DeliveryResult{Status: types.DeliveryQueued}, nil
}

func (c *approvalCodex) expectSteer(t *testing.T, from, to string, uid uuid.UUID, text string) {
	t.Helper()

	if len(c.notices) == 0 {
		t.Fatal("no Codex notice was delivered")
	}
	notice := c.notices[len(c.notices)-1]
	for _, part := range []string{"Arrow · steer от " + from, "message_id: " + uid.String(), "\n\n" + text + "\n\n"} {
		if !strings.Contains(notice.text, part) {
			t.Fatalf("Codex notice to %s lacks %q: %q", notice.to, part, notice.text)
		}
	}
	if notice.to.String() != to {
		t.Fatalf("unexpected Codex notice to %s: %q", notice.to, notice.text)
	}
}

type approvalTelegramMessage struct {
	ChatID          int64           `json:"chat_id"`
	ReplyParameters json.RawMessage `json:"reply_parameters"`
	RichMessage     struct {
		Markdown string `json:"markdown"`
	} `json:"rich_message"`
}

func newApprovalTelegram(t *testing.T, decision string) (*httptest.Server, <-chan approvalTelegramMessage) {
	t.Helper()

	sent := make(chan approvalTelegramMessage, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bot"+approvalTelegramToken+"/sendRichMessage", func(w http.ResponseWriter, r *http.Request) {
		var message approvalTelegramMessage
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			http.Error(w, "invalid approval request", http.StatusBadRequest)
			return
		}
		select {
		case sent <- message:
		default:
			http.Error(w, "unexpected extra message", http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]int{"message_id": approvalQuestionID},
		})
	})
	mux.HandleFunc("POST /bot"+approvalTelegramToken+"/getUpdates", func(w http.ResponseWriter, r *http.Request) {
		var query struct {
			Offset int64 `json:"offset"`
		}
		if err := json.NewDecoder(r.Body).Decode(&query); err != nil || query.Offset != 0 {
			http.Error(w, "unexpected updates request", http.StatusBadRequest)
			return
		}
		reply := telegramclient.Update{
			ID: 1,
			Message: &telegramclient.Message{
				ID:             approvalOwnerReplyID,
				From:           &telegramclient.User{ID: approvalOwnerID},
				Chat:           telegramclient.Chat{ID: approvalOwnerID, Type: "private"},
				Text:           decision,
				ReplyToMessage: &telegramclient.Message{ID: approvalQuestionID},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []telegramclient.Update{reply}})
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, sent
}
