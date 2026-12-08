package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"braces.dev/errtrace"
)

// Harness identifies the client used to deliver an agent notification.
// System agents (user, telegram) have no client session.
type Harness string

const (
	HarnessCodex  Harness = "codex"
	HarnessClaude Harness = "claude"
	HarnessSystem Harness = "system"
)

func ParseHarness(value string) (Harness, error) {
	harness := Harness(value)
	if err := harness.Validate(); err != nil {
		return "", errtrace.Wrap(err)
	}
	return harness, nil
}

func (h Harness) Validate() error {
	if h != HarnessCodex && h != HarnessClaude && h != HarnessSystem {
		return errtrace.New("unsupported agent harness")
	}
	return nil
}

// ValidateSession accepts only harnesses that own a client session; system
// is reserved for the built-in user and telegram agents.
func (h Harness) ValidateSession() error {
	if h != HarnessCodex && h != HarnessClaude {
		return errtrace.New("harness must be codex or claude")
	}
	return nil
}

func (h Harness) String() string { return string(h) }

func (h Harness) MarshalText() ([]byte, error) {
	if err := h.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return []byte(h), nil
}

func (h *Harness) UnmarshalText(data []byte) error {
	value, err := ParseHarness(string(data))
	if err != nil {
		return errtrace.Wrap(err)
	}
	*h = value
	return nil
}

func (h *Harness) Decode(value string) error {
	return h.UnmarshalText([]byte(value))
}

func (h Harness) MarshalJSON() ([]byte, error) {
	if err := h.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return json.Marshal(string(h))
}

func (h *Harness) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return errtrace.Wrap(err)
	}
	return h.UnmarshalText([]byte(value))
}

func (h *Harness) Scan(value any) error {
	switch value := value.(type) {
	case string:
		return h.UnmarshalText([]byte(value))
	case []byte:
		return h.UnmarshalText(value)
	default:
		return fmt.Errorf("invalid harness type %T", value)
	}
}

func (h Harness) Value() (driver.Value, error) {
	if err := h.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return string(h), nil
}
