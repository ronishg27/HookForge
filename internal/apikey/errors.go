package apikey

import "errors"

var (
	ErrNotFound     = errors.New("API key not found")
	ErrInvalidKey   = errors.New("invalid API key")
	ErrInvalidInput = errors.New("invalid API key input")
)

var ErrInvalidPermissions = errors.New("invalid API key permissions")
