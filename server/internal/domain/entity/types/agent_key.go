package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"

	"braces.dev/errtrace"
)

// AgentKey is the public address of an agent.
type AgentKey string

const (
	UserAgentKey     AgentKey = "user"
	TelegramAgentKey AgentKey = "telegram"
	// MasterAgentKey has no record: it addresses the built-in agent from TELEGRAM_MASTER.
	MasterAgentKey AgentKey = "master-arrow"
	CodexAgentKey  AgentKey = "arrow-codex"
	ClaudeAgentKey AgentKey = "arrow-claude"
)

// ParseAgentKey validates the public registry identifier.
func ParseAgentKey(raw string) (AgentKey, error) {
	matched, err := regexp.MatchString(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`, raw)
	if err != nil {
		return "", errtrace.Wrap(err)
	}
	if !matched || len(raw) > maxAgentKeyLength {
		return "", errtrace.Wrap(fmt.Errorf("agent_key must be lowercase letters and digits separated by single hyphens, start with a letter, and be at most %d characters", maxAgentKeyLength))
	}

	return AgentKey(raw), nil
}

func (key AgentKey) Enum() string { return string(key) }

func (key AgentKey) String() string { return key.Enum() }

func (key AgentKey) IsZero() bool { return key == "" }

func (key AgentKey) IsMaster() bool { return key == MasterAgentKey }

func (key AgentKey) IsBuiltin() bool { return key == CodexAgentKey || key == ClaudeAgentKey }

// IsReserved marks addresses that registration cannot take.
func (key AgentKey) IsReserved() bool {
	return key.IsMaster() || key.IsBuiltin() || key == UserAgentKey || key == TelegramAgentKey
}

func (key AgentKey) Validate() error {
	_, err := ParseAgentKey(key.Enum())
	return errtrace.Wrap(err)
}

func (key AgentKey) MarshalJSON() ([]byte, error) {
	if err := key.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return json.Marshal(key.Enum())
}

func (key *AgentKey) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return errtrace.Wrap(err)
	}
	parsed, err := ParseAgentKey(value)
	if err != nil {
		return errtrace.Wrap(err)
	}
	*key = parsed
	return nil
}

func (key *AgentKey) Scan(value any) error {
	var raw string
	switch value := value.(type) {
	case string:
		raw = value
	case []byte:
		raw = string(value)
	default:
		return fmt.Errorf("invalid agent key type %T", value)
	}
	parsed, err := ParseAgentKey(raw)
	if err != nil {
		return errtrace.Wrap(err)
	}
	*key = parsed
	return nil
}

func (key AgentKey) Value() (driver.Value, error) {
	if err := key.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return key.Enum(), nil
}
