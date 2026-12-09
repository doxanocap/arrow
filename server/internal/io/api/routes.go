package api

import (
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/agents"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/messages"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/status"
	"github.com/doxanocap/arrow/server/internal/io/api/controllers/threads"
	"github.com/doxanocap/arrow/server/internal/io/api/middleware"
)

func (s *Server) SetupRoutes(
	a agents.Controller,
	m messages.Controller,
	st status.Controller,
	catalog threads.Service,
	agentService middleware.AgentService,
	ownerToken string,
) *Server {
	v1 := s.srv.Group("/api/v1")
	agentContext := middleware.AgentContext(agentService, ownerToken)

	v1.GET("/status", st.GetStatus())

	t := threads.New(catalog)
	providers := v1.Group("/providers")
	providers.GET("/codex/threads", threads.GetThreads(catalog))
	providers.GET("/claude/threads", t.GetClaudeThreads())

	agents := v1.Group("/agents")
	agents.GET("", a.GetAgents())
	agents.GET("/:agent_key", a.GetAgent())
	v1.GET("/messages", m.GetMessages())

	private := v1.Group("/private")
	private.POST("/agents", a.PostAgent())
	private.PATCH("/agents/:agent_key", a.PatchAgent())
	private.GET("/agents", a.GetOwnerAgents(), agentContext)
	private.GET("/agents/me", a.GetCurrentAgent(), agentContext)
	private.GET("/agents/:agent_key", a.GetOwnerAgent(), agentContext)
	private.GET("/master-prompt", a.GetMasterPrompt(), agentContext)
	private.POST("/messages/send", m.PostMessage(), agentContext)
	private.GET("/messages/inbox", m.GetInbox(), agentContext)
	private.GET("/messages/history/:agent_key", m.GetHistory(), agentContext)
	private.POST("/messages/:message_id/ack", m.PostAck(), agentContext)
	private.POST("/messages/:message_id/take", m.PostTake(), agentContext)
	private.POST("/messages/:message_id/close", m.PostClose(), agentContext)

	v1.GET("/timeouts", m.GetTimeouts())
	return s
}
