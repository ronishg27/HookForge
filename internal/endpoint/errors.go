package endpoint

import "errors"

var (
	ErrNotFound     = errors.New("endpoint not found")
	ErrInvalidInput = errors.New("invalid endpoint input")

	ErrSubscriptionNotFound = errors.New("subscription not found")
	ErrSubscriptionExists   = errors.New("subscription already exists")

	ErrSecretManagerUnavailable = errors.New("endpoint secret manager unavailable")
)
