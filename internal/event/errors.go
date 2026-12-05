package event

import "errors"

var (
	ErrNotFound     = errors.New("event not found")
	ErrInvalidInput = errors.New("invalid event input")
)
