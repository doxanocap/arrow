package telegram

import (
	"context"
	"strings"

	"braces.dev/errtrace"

	telegramclient "github.com/doxanocap/arrow/server/internal/clients/telegram"
)

type (
	// Handler handles one update and advances the offset itself.
	Handler func(ctx context.Context, update telegramclient.Update) error
	// Middleware runs before the route is matched.
	Middleware func(next Handler) Handler
)

type route struct {
	pattern string
	handler Handler
}

// Router routes owner messages like HTTP routes. It matches the trimmed text:
// "*" matches any text, "/fin*" matches by prefix, any other pattern matches
// exactly. Middlewares run first, then the first matching route wins.
type Router struct {
	middlewares []Middleware
	routes      []route
}

func NewRouter() *Router {
	return &Router{}
}

func (r *Router) Use(middleware Middleware) {
	r.middlewares = append(r.middlewares, middleware)
}

func (r *Router) Handle(pattern string, handler Handler) {
	r.routes = append(r.routes, route{pattern: pattern, handler: handler})
}

// Serve handles updates in order and stops at the first error, so the failed
// update is read again on the next poll.
func (r *Router) Serve(ctx context.Context, updates []telegramclient.Update) error {
	handler := r.match
	for i := len(r.middlewares) - 1; i >= 0; i-- {
		handler = r.middlewares[i](handler)
	}

	for _, update := range updates {
		if err := handler(ctx, update); err != nil {
			return errtrace.Wrap(err)
		}
	}

	return nil
}

func (r *Router) match(ctx context.Context, update telegramclient.Update) error {
	text := strings.TrimSpace(update.Message.Text)
	for _, route := range r.routes {
		prefix, wildcard := strings.CutSuffix(route.pattern, "*")
		if text == route.pattern || (wildcard && strings.HasPrefix(text, prefix)) {
			return errtrace.Wrap(route.handler(ctx, update))
		}
	}

	return nil
}
