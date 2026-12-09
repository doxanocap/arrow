package telegram

import (
	"fmt"
	"strings"

	"github.com/samber/lo"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// formatAgents lists built-in agents with their state and the master
// mark, then registered agents. Service addresses user and telegram are hidden.
func (h *Handlers) formatAgents(
	agents []entity.Agent,
	threads []dto.Thread,
	codexUnavailable bool,
) string {
	var (
		text     strings.Builder
		builtins []entity.Agent
		others   []entity.Agent
		claude   []entity.Agent
	)
	for _, agent := range agents {
		switch {
		case agent.Key() == types.UserAgentKey || agent.Key() == types.TelegramAgentKey:
			continue
		case agent.Key().IsBuiltin():
			builtins = append(builtins, agent)
		default:
			others = append(others, agent)
		}
		if agent.Harness() == types.HarnessClaude && agent.Session() != nil {
			claude = append(claude, agent)
		}
	}

	text.WriteString("Arrow · Agents\n\nBuilt-in")
	for _, agent := range builtins {
		state := "unavailable"
		if h.builtins.BuiltinErr(agent.Key()) == nil {
			state = "available"
		}
		fmt.Fprintf(&text, "\n%s · %s", agent.Key(), state)
		if agent.Key() == h.cfg.Master {
			text.WriteString(" · master")
		}
	}

	text.WriteString("\n\nRegistry")
	if len(others) == 0 {
		text.WriteString("\nNo agents")
	}
	for _, agent := range others {
		fmt.Fprintf(&text, "\n%s · %s", agent.Key(), agent.Role())
	}

	text.WriteString("\n\nCodex sessions")
	if codexUnavailable {
		text.WriteString("\nCatalog unavailable or data outdated")
	}
	if !codexUnavailable && len(threads) == 0 {
		text.WriteString("\nNo sessions")
	}
	for _, thread := range threads {
		name := "Untitled"
		if thread.Name != nil && strings.TrimSpace(*thread.Name) != "" {
			name = *thread.Name
		}
		fmt.Fprintf(&text, "\n%s · %s", name, thread.ID)
	}

	// Claude has no catalog: its sessions are the registered Claude agents.
	text.WriteString("\n\nClaude sessions")
	if len(claude) == 0 {
		text.WriteString("\nNo sessions")
	}
	for _, agent := range claude {
		fmt.Fprintf(&text, "\n%s · %s", agent.Key(), lo.FromPtr(agent.Session()))
	}

	return text.String()
}
