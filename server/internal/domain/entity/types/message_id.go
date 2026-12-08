package types

import (
	"braces.dev/errtrace"
	"github.com/google/uuid"
)

// ParseMessageID accepts a nonzero UUID.
func ParseMessageID(raw string) (uuid.UUID, error) {
	value, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, errtrace.Wrap(err)
	}
	if value == uuid.Nil {
		return uuid.Nil, errtrace.New("message ID must be nonzero")
	}
	if value.String() != raw {
		return uuid.Nil, errtrace.New("message ID must be a canonical UUID")
	}

	return value, nil
}
