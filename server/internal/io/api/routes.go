package api

import (
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/agents"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/messages"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/status"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/threads"
	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
)

// SetupRoutes registers three levels of access under /api/v1:
// public routes without a token, /agent for agent sessions and /user for the
// owner's window.
func (s *Server) SetupRoutes(
	a agents.Controller,
	m messages.Controller,
	st status.Controller,
	catalog threads.Service,
	agentService middleware.AgentService,
	ownerToken string,
) *Server {
	t := threads.New(catalog)
	agentContext := middleware.AgentContext(agentService, ownerToken)

	api := s.srv.Group("/api")
	{
		v1 := api.Group("/v1")
		{
			v1.GET("/status", st.GetStatus())
			v1.GET("/agents", a.GetAgents())
			v1.GET("/agents/:agent_key", a.GetAgent())
			v1.GET("/messages", m.GetMessages())
			v1.GET("/timeouts", m.GetTimeouts())
			v1.GET("/providers/codex/threads", threads.GetThreads(catalog))
			v1.GET("/providers/claude/threads", t.GetClaudeThreads())

			// Agent sessions only: X-Session-Key claude=<UUID> or codex=<key>.
			agent := v1.Group("/agent", middleware.AgentSessionOnly())
			{
				// The session is not in the registry yet, so no lookup here.
				agent.POST("/agents", a.PostAgent())

				registered := agent.Group("", agentContext)
				{
					registered.PATCH("/agents/:agent_key", a.PatchAgent())
					registered.GET("/agents/me", a.GetCurrentAgent())
					registered.POST("/messages/send", m.PostMessage())
					registered.GET("/messages/inbox", m.GetInbox())
					registered.GET("/messages/history/:agent_key", m.GetHistory())
					registered.POST("/messages/:message_id/take", m.PostTake())
					registered.POST("/messages/:message_id/ack", m.PostAck())
				}
			}

			// The owner's window only: X-Session-Key owner=<TOKEN>.
			user := v1.Group("/user", middleware.OwnerOnly(ownerToken), agentContext)
			{
				user.GET("/agents", a.GetOwnerAgents())
				// The window acts as the user agent: the same handlers as /agent.
				user.PATCH("/agents/:agent_key", a.PatchAgent())
				user.GET("/agents/me", a.GetCurrentAgent())
				user.POST("/messages/send", m.PostMessage())
				user.GET("/messages/inbox", m.GetInbox())
				user.GET("/messages/history/:agent_key", m.GetHistory())
				user.POST("/messages/:message_id/take", m.PostTake())
				user.POST("/messages/:message_id/ack", m.PostAck())
				user.POST("/messages/:message_id/close", m.PostClose())
			}
		}
	}
	return s
}
