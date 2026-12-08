package types

import (
	"strconv"

	"braces.dev/errtrace"
)

type ID int64

func ParseID(raw string) (ID, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, errtrace.Wrap(err)
	}
	if value <= 0 {
		return 0, errtrace.New("ID must be positive")
	}
	return ID(value), nil
}

func (id ID) Int64() int64 { return int64(id) }

func (id ID) IsValid() bool { return id > 0 }
