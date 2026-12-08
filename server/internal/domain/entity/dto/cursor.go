package dto

import (
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	cursorTimeLayout = "2006-01-02T15:04:05.000Z"
	cursorTimeLength = len(cursorTimeLayout)
	cursorLength     = cursorTimeLength + 16
)

type Cursor struct {
	SentAt time.Time
	ID uuid.UUID
}

func (c Cursor) Encode() string {
	var data [cursorLength]byte

	copy(data[:cursorTimeLength], c.SentAt.UTC().Format(cursorTimeLayout))
	copy(data[cursorTimeLength:], c.ID[:])

	return base64.RawURLEncoding.EncodeToString(data[:])
}

func ParseCursor(value string) (Cursor, error) {
	if len(value) != base64.RawURLEncoding.EncodedLen(cursorLength) {
		return Cursor{}, errors.New("invalid cursor")
	}

	data, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(data) != cursorLength {
		return Cursor{}, errors.New("invalid cursor")
	}

	sentAt, err := time.Parse(cursorTimeLayout, string(data[:cursorTimeLength]))
	if err != nil {
		return Cursor{}, errors.New("invalid cursor")
	}

	id, err := uuid.FromBytes(data[cursorTimeLength:])
	if err != nil || id == uuid.Nil {
		return Cursor{}, errors.New("invalid cursor")
	}

	return Cursor{SentAt: sentAt, ID: id}, nil
}
