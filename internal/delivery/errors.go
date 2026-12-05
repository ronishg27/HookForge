package delivery

import "errors"

var (
	ErrNotFound                = errors.New("delivery not found")
	ErrInvalidInput            = errors.New("invalid delivery input")
	ErrInvalidTransition       = errors.New("invalid delivery state transition")
	ErrLeaseLost               = errors.New("delivery lease lost")
	ErrAttemptNotFound         = errors.New("delivery attempt not found")
	ErrAttemptAlreadyCompleted = errors.New("delivery attempt already completed")
)
