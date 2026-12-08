package sqlite

import (
	"database/sql/driver"
	"fmt"
	"time"
)

const timeLayout = "2006-01-02T15:04:05.000Z"

// Time converts nullable UTC timestamps to and from their SQLite representation.
type Time struct {
	Time  time.Time
	Valid bool
}

func NewTime(value *time.Time) Time {
	if value == nil {
		return Time{}
	}

	return Time{Time: *value, Valid: true}
}

func (t Time) Value() (driver.Value, error) {
	if !t.Valid {
		return nil, nil
	}

	text := t.Time.UTC().Format(timeLayout)
	if len(text) != len(timeLayout) {
		return nil, fmt.Errorf("SQLite timestamp year out of range")
	}

	return text, nil
}

func (t *Time) Scan(value any) error {
	*t = Time{}
	if value == nil {
		return nil
	}

	var text string
	switch value := value.(type) {
	case string:
		text = value
	case []byte:
		text = string(value)
	default:
		return fmt.Errorf("invalid SQLite timestamp type %T", value)
	}

	parsed, err := time.Parse(timeLayout, text)
	if err != nil || parsed.Format(timeLayout) != text {
		return fmt.Errorf("invalid SQLite timestamp %q", text)
	}

	t.Time = parsed
	t.Valid = true
	return nil
}

func (t Time) Pointer() *time.Time {
	if !t.Valid {
		return nil
	}

	return &t.Time
}
