package ingestion

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid event input")
	ErrIdempotencyConflict = errors.New("idempotency key already used with a different request")
)
