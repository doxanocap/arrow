package api

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	echomiddle "github.com/labstack/echo/v4/middleware"
	echoSwagger "github.com/swaggo/echo-swagger"

	_ "github.com/doxanocap/arrow/server/docs"
	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
)

type Server struct {
	srv *echo.Echo
	requests sync.WaitGroup
}

func NewServer(host string, port int) *Server {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	// ErrorMW writes the response; LogMW receives the same error afterward.
	e.HTTPErrorHandler = func(error, echo.Context) {}
	e.Use(
		middleware.RequestIDMW(),
		middleware.LogMW(),
		middleware.ErrorMW(),
		middleware.RecoverMW(),
		echomiddle.BodyLimit("64K"),
	)
	e.Server = &http.Server{
		Addr: net.JoinHostPort(host, strconv.Itoa(port)),
		Handler: e,
		ReadHeaderTimeout: 5*time.Second,
		ReadTimeout: 15*time.Second,
		WriteTimeout: 0, // A bounded multi-recipient send may outlive a single CLI timeout.
		IdleTimeout: 60*time.Second,
	}
	e.GET("/swagger/", func(c echo.Context) error {
		return c.Redirect(http.StatusTemporaryRedirect, "index.html")
	})
	e.GET("/swagger/*", echoSwagger.WrapHandler)

	return &Server{srv: e}
}

func (s *Server) Serve(ctx context.Context) error {
	s.srv.Server.BaseContext = func(net.Listener) context.Context { return ctx }
	s.srv.Server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		defer s.requests.Done()
		s.srv.ServeHTTP(w, r)
	})
	return s.srv.Server.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Server.Shutdown(ctx)
}

func (s *Server) Close() error {
	return s.srv.Server.Close()
}

func (s *Server) Wait() {
	s.requests.Wait()
}
