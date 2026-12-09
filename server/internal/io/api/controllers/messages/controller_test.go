package messages_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/messages"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

const sendPath = "/api/v1/private/messages/send"

type sendService struct {
	messages.Service
	id uuid.UUID
}

func (s *sendService) Send(context.Context, entity.Agent, dto.SendIn) ([]dto.RecipientResult, error) {
	return []dto.RecipientResult{{To: "reviewer", MessageID: &s.id}}, nil
}

type tenv struct {
	t      *testing.T
	router *echo.Echo
	caller entity.Agent
	id     uuid.UUID
}

func newTenv(t *testing.T) *tenv {
	t.Helper()

	caller, err := entity.NewAgent("author", "requester", "", types.HarnessCodex)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	controller := messages.New(&sendService{id: id})
	router := echo.New()
	router.HTTPErrorHandler = func(error, echo.Context) {}
	router.Use(middleware.RequestIDMW(), middleware.ErrorMW())
	router.POST(sendPath, controller.PostMessage())

	return &tenv{t: t, router: router, caller: caller, id: id}
}

func (env *tenv) send(body string) *httptest.ResponseRecorder {
	env.t.Helper()

	ctx := ctxkey.WithAgent(env.t.Context(), env.caller)
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, sendPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	env.router.ServeHTTP(response, request)
	return response
}

func TestSendHTTP(t *testing.T) {
	t.Run("returns the UID of the stored message", func(t *testing.T) {
		env := newTenv(t)

		response := env.send(`{"to":["reviewer"],"text":"Check the result"}`)

		if response.Code != http.StatusOK {
			t.Fatalf("HTTP = %d: %s", response.Code, response.Body)
		}
		var out models.SendResult
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Results) != 1 || out.Results[0].ID == nil || *out.Results[0].ID != env.id {
			t.Fatalf("expected message UID %s, got %+v", env.id, out.Results)
		}
	})

	t.Run("rejects sending without a recipient", func(t *testing.T) {
		env := newTenv(t)

		response := env.send(`{"text":"Check the result"}`)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("HTTP = %d, want 400: %s", response.Code, response.Body)
		}
	})
}
