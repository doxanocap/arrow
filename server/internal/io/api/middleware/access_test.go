package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
)

func TestAccessGroups(t *testing.T) {
	const token = "owner-token"
	ok := func(ectx echo.Context) error { return ectx.NoContent(http.StatusNoContent) }

	router := echo.New()
	router.Use(middleware.RequestIDMW(), middleware.ErrorMW())
	router.HTTPErrorHandler = func(error, echo.Context) {}
	router.GET("/public", ok)
	router.GET("/agent", ok, middleware.AgentSessionOnly())
	router.GET("/user", ok, middleware.OwnerOnly(token))
	router.GET("/user/messages/send", ok, middleware.OwnerOnly(token))
	router.GET("/user/messages/take", ok, middleware.OwnerOnly(token))

	for _, tc := range []struct {
		name, path, key string
		want            int
	}{
		{"public without a key", "/public", "", http.StatusNoContent},
		{"agent route without a key", "/agent", "", http.StatusUnauthorized},
		{"agent route with a Claude key", "/agent", "claude=427daf55-d722-47ed-914b-9c4f8a719935", http.StatusNoContent},
		{"agent route with a Codex key", "/agent", "codex=thread-1", http.StatusNoContent},
		{"agent route with the owner key", "/agent", "owner=" + token, http.StatusForbidden},
		{"agent route with a malformed key", "/agent", "garbage", http.StatusBadRequest},
		{"user route without a key", "/user", "", http.StatusUnauthorized},
		{"user route with an agent key", "/user", "claude=427daf55-d722-47ed-914b-9c4f8a719935", http.StatusForbidden},
		{"user route with a wrong token", "/user", "owner=wrong", http.StatusForbidden},
		{"user route with the owner key", "/user", "owner=" + token, http.StatusNoContent},
		{"owner sends from the window", "/user/messages/send", "owner=" + token, http.StatusNoContent},
		{"agent cannot send as the owner", "/user/messages/send", "codex=thread-1", http.StatusForbidden},
		{"agent cannot take as the owner", "/user/messages/take", "claude=427daf55-d722-47ed-914b-9c4f8a719935", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
			if tc.key != "" {
				request.Header.Set("X-Session-Key", tc.key)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("HTTP = %d, want %d", response.Code, tc.want)
			}
		})
	}
}
