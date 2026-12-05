package delivery

import (
	"time"

	"github.com/google/uuid"
)

type DeliveryAttempt struct {
	ID             uuid.UUID
	DeliveryID     uuid.UUID
	AttemptNumber  int
	ResponseStatus *int
	ResponseBody   *string
	ErrorMessage   *string
	DurationMS     *int64
	StartedAt      time.Time
	CompletedAt    *time.Time
}

type AttemptResult struct {
	ResponseStatus *int
	ResponseBody   *string
	ErrorMessage   *string
	DurationMS     int64
	CompletedAt    time.Time
}
