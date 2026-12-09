package agents_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/agents"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/models"
	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
	"github.com/doxanocap/arrow/server/internal/pkg/ctxkey"
)

const (
	registerPath = "/api/v1/private/agents"
	validBody    = `{"agent_key":"reviewer","role":"review","harness":"codex","session_id":"review-session","cwd":"/tmp"}`
)

type registerService struct {
	agents.Service
	agent   entity.Agent
	err     error
	updated *dto.AgentUpdate
}

func (s *registerService) Register(context.Context, dto.RegisterAgentIn) (entity.Agent, error) {
	return s.agent, s.err
}

func (s *registerService) Update(_ context.Context, _ types.AgentKey, fields dto.AgentUpdate) (entity.Agent, error) {
	s.updated = &fields
	return s.agent, s.err
}

func (s *registerService) List(context.Context) ([]entity.Agent, error) {
	return []entity.Agent{s.agent}, s.err
}

func (s *registerService) Get(context.Context, dto.AgentFilter) (entity.Agent, error) {
	return s.agent, s.err
}

type tenv struct {
	t       *testing.T
	router  *echo.Echo
	service *registerService
}

func newTenv(t *testing.T) *tenv {
	t.Helper()

	agent, err := entity.NewAgent("reviewer", "review", "", types.HarnessCodex)
	if err != nil {
		t.Fatal(err)
	}
	service := &registerService{agent: agent}
	controller := agents.New(service)
	router := echo.New()
	router.HTTPErrorHandler = func(error, echo.Context) {}
	router.Use(middleware.RequestIDMW(), middleware.ErrorMW())
	router.POST(registerPath, controller.PostAgent())
	router.PATCH(registerPath+"/:agent_key", controller.PatchAgent())

	return &tenv{t: t, router: router, service: service}
}

func (env *tenv) register(body string) *httptest.ResponseRecorder {
	env.t.Helper()
	return env.do(http.MethodPost, registerPath, body)
}

func (env *tenv) do(method, path, body string) *httptest.ResponseRecorder {
	env.t.Helper()

	request := httptest.NewRequestWithContext(env.t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	env.router.ServeHTTP(response, request)
	return response
}

func TestRegisterHTTP(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		err    error
		status int
	}{
		{"возвращает созданного агента", validBody, nil, http.StatusCreated},
		{"отклоняет пустые данные", `{}`, nil, http.StatusBadRequest},
		{"требует рабочую папку", `{"agent_key":"reviewer","role":"review","harness":"codex","session_id":"review-session"}`, nil, http.StatusBadRequest},
		{"возвращает конфликт ключа", validBody, errs.ErrConflict("agent key already exists"), http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTenv(t)
			env.service.err = tc.err

			response := env.register(tc.body)

			if response.Code != tc.status {
				t.Fatalf("HTTP = %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if tc.status == http.StatusCreated {
				var out models.Agent
				if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
					t.Fatal(err)
				}
				if out.Key != env.service.agent.Key() {
					t.Fatalf("agent_key = %q, want %q", out.Key, env.service.agent.Key())
				}
			}
		})
	}
}

func TestPatchAgentHTTP(t *testing.T) {
	const claudeSession = "0b6c3f9e-3f0a-4c1e-9d2a-7c5e8f1a2b3c"
	for _, tc := range []struct {
		name   string
		key    string
		body   string
		err    error
		status int
	}{
		{"меняет роль", "reviewer", `{"role":"lead"}`, nil, http.StatusOK},
		{"переводит мастера на Claude", "master-arrow", `{"harness":"claude","session_id":"` + claudeSession + `"}`, nil, http.StatusOK},
		{"требует harness вместе с session_id", "reviewer", `{"harness":"claude"}`, nil, http.StatusBadRequest},
		{"проверяет UUID сессии Claude", "reviewer", `{"harness":"claude","session_id":"not-a-uuid"}`, nil, http.StatusBadRequest},
		{"возвращает отсутствие агента", "ghost", `{"role":"lead"}`, errs.ErrNotFound(), http.StatusNotFound},
		{"возвращает конфликт сессии", "reviewer", `{"harness":"codex","session_id":"taken"}`, errs.ErrConflict("session is registered to another agent key"), http.StatusConflict},
		{"отклоняет пустое тело", "reviewer", `{}`, nil, http.StatusBadRequest},
		{"переименовывает агента", "reviewer", `{"agent_key":"critic"}`, nil, http.StatusOK},
		{"принимает прежний адрес встроенного агента", "arrow-claude", `{"agent_key":"arrow-claude","role":"lead"}`, nil, http.StatusOK},
		{"не переименовывает зарезервированного агента", "arrow-claude", `{"agent_key":"critic"}`, nil, http.StatusBadRequest},
		{"не отдаёт зарезервированный адрес", "reviewer", `{"agent_key":"telegram"}`, nil, http.StatusBadRequest},
		{"проверяет формат нового адреса", "reviewer", `{"agent_key":"Bad_Key"}`, nil, http.StatusBadRequest},
		{"возвращает конфликт адреса", "reviewer", `{"agent_key":"taken"}`, errs.ErrConflict("agent key already exists"), http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTenv(t)
			env.service.err = tc.err

			response := env.do(http.MethodPatch, registerPath+"/"+tc.key, tc.body)

			if response.Code != tc.status {
				t.Fatalf("HTTP = %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if tc.status == http.StatusBadRequest && env.service.updated != nil {
				t.Fatalf("invalid request reached the service: %+v", env.service.updated)
			}
		})
	}
}

func TestOwnerAgentsHTTP(t *testing.T) {
	user, err := entity.NewAgent(types.UserAgentKey, "user", "", types.HarnessSystem)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		caller entity.Agent
		path   string
		status int
	}{
		{"владелец читает список", user, "/agents", http.StatusOK},
		{"владелец читает агента", user, "/agents/reviewer", http.StatusOK},
		{"сессия агента не читает список", newTenv(t).service.agent, "/agents", http.StatusForbidden},
		{"сессия агента не читает карточку", newTenv(t).service.agent, "/agents/reviewer", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTenv(t)
			controller := agents.New(env.service)
			router := echo.New()
			router.Use(middleware.RequestIDMW(), middleware.ErrorMW(), func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(ectx echo.Context) error {
					request := ectx.Request()
					ectx.SetRequest(request.WithContext(ctxkey.WithAgent(request.Context(), tc.caller)))
					return next(ectx)
				}
			})
			router.HTTPErrorHandler = func(error, echo.Context) {}
			router.GET("/agents", controller.GetOwnerAgents())
			router.GET("/agents/:agent_key", controller.GetOwnerAgent())

			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf("HTTP = %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if tc.status == http.StatusOK && !strings.Contains(response.Body.String(), `"harness"`) {
				t.Fatalf("response has no harness: %s", response.Body)
			}
		})
	}
}
