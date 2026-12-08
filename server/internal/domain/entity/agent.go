package entity

import (
	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// Agent identifies a registered session independently of any group.
type Agent struct {
	id          types.ID
	key         types.AgentKey
	role        string
	description string
	harness     types.Harness
	session     *string
	cwd         *types.CWD
}

// NewAgent assembles an agent from the values prepared by the caller.
func NewAgent(
	key types.AgentKey,
	role string,
	description string,
	harness types.Harness,
) (Agent, error) {
	agent := Agent{
		key:         key,
		role:        role,
		description: description,
		harness:     harness,
	}
	if err := agent.Validate(); err != nil {
		return Agent{}, errtrace.Wrap(err)
	}

	return agent, nil
}

// ScanAgent restores the persisted member without changing its values.
func ScanAgent(
	id types.ID,
	key types.AgentKey,
	role string,
	description string,
	harness types.Harness,
	session *string,
	cwd *types.CWD,
) (Agent, error) {
	agent := Agent{
		key:         key,
		id:          id,
		role:        role,
		description: description,
		harness:     harness,
		session:     session,
		cwd:         cwd,
	}
	if err := agent.Validate(); err != nil {
		return Agent{}, errtrace.Wrap(err)
	}

	return agent, nil
}

func (a Agent) Validate() error {
	if err := a.harness.Validate(); err != nil {
		return errtrace.Wrap(err)
	}
	if a.id < 0 {
		return errtrace.New("agent ID must not be negative")
	}
	if err := a.key.Validate(); err != nil {
		return errtrace.Wrap(err)
	}
	if a.cwd != nil {
		if err := a.cwd.Validate(); err != nil {
			return errtrace.Wrap(err)
		}
	}

	return nil
}

func (a Agent) ID() types.ID         { return a.id }
func (a Agent) Key() types.AgentKey   { return a.key }
func (a Agent) Role() string        { return a.role }
func (a Agent) Description() string { return a.description }
func (a Agent) Harness() types.Harness { return a.harness }
func (a Agent) Session() *string     { return a.session }
func (a Agent) CWD() *types.CWD { return a.cwd }

func (a *Agent) SetSession(session *string) {
	a.session = session
}

func (a *Agent) SetCWD(cwd *types.CWD) error {
	next := *a
	next.cwd = cwd
	if err := next.Validate(); err != nil {
		return errtrace.Wrap(err)
	}

	*a = next
	return nil
}
