package domain

import (
	"errors"
	"uuid"
)

var ErrInvalidID = errors.New("expected a non-nil UUID")

type ID uuid.UUID

func NewID() ID {
	return ID(uuid.New())
}

func ParseID(text string) (ID, error) {
	value, err := uuid.Parse(text)
	if err != nil || value == uuid.Nil() {
		return ID{}, ErrInvalidID
	}
	return ID(value), nil
}

func (id ID) IsZero() bool {
	return id == ID{}
}

func (id ID) String() string {
	return uuid.UUID(id).String()
}

func (id ID) MarshalText() ([]byte, error) {
	return uuid.UUID(id).MarshalText()
}

func (id *ID) UnmarshalText(text []byte) error {
	parsed, err := ParseID(string(text))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}
