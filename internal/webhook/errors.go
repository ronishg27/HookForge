package webhook

import "errors"

var (
	ErrDestinationRejected   = errors.New("destination rejected")
	ErrInvalidWebhookRequest = errors.New("invalid webhook request")
)
