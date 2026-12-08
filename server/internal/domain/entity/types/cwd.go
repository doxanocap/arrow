package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"braces.dev/errtrace"
)

// CWD is an absolute working directory path supplied by an agent session.
type CWD struct {
	path string
}

func ParseCWD(value string) (CWD, error) {
	if !filepath.IsAbs(value) || strings.IndexByte(value, 0) >= 0 {
		return CWD{}, errtrace.New("cwd must be a nonempty absolute path without NUL bytes")
	}
	return CWD{path: value}, nil
}

func (cwd CWD) String() string { return cwd.path }

func (cwd CWD) Validate() error {
	_, err := ParseCWD(cwd.path)
	return errtrace.Wrap(err)
}

func (cwd CWD) MarshalText() ([]byte, error) {
	if err := cwd.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return []byte(cwd.path), nil
}

func (cwd *CWD) UnmarshalText(data []byte) error {
	value, err := ParseCWD(string(data))
	if err != nil {
		return errtrace.Wrap(err)
	}
	*cwd = value
	return nil
}

func (cwd *CWD) Decode(value string) error {
	return cwd.UnmarshalText([]byte(value))
}

func (cwd CWD) MarshalJSON() ([]byte, error) {
	if err := cwd.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return json.Marshal(cwd.path)
}

func (cwd *CWD) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return errtrace.Wrap(err)
	}
	return cwd.UnmarshalText([]byte(value))
}

func (cwd *CWD) Scan(value any) error {
	switch value := value.(type) {
	case string:
		return cwd.UnmarshalText([]byte(value))
	case []byte:
		return cwd.UnmarshalText(value)
	default:
		return fmt.Errorf("invalid cwd type %T", value)
	}
}

func (cwd CWD) Value() (driver.Value, error) {
	if err := cwd.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}
	return cwd.path, nil
}
