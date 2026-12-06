package worker

import (
	"errors"
	"time"
)

var ErrInvalidRetryPolicy = errors.New("invalid retry policy")

type RetryPolicy struct {
	MaxAttempts  int
	InitialDelay time.Duration
	MaxDelay     time.Duration
}

func NewRetryPolicy(
	maxAttempts int,
	initialDelay time.Duration,
	maxDelay time.Duration,
) (RetryPolicy, error) {
	if maxAttempts <= 0 ||
		initialDelay <= 0 ||
		maxDelay <= 0 ||
		initialDelay > maxDelay {
		return RetryPolicy{}, ErrInvalidRetryPolicy
	}

	return RetryPolicy{
		MaxAttempts:  maxAttempts,
		InitialDelay: initialDelay,
		MaxDelay:     maxDelay,
	}, nil
}

// NextAttemptAt calculates when a failed delivery may be retried.
// attemptNumber is the attempt that just completed.
func (p RetryPolicy) NextAttemptAt(
	attemptNumber int,
	retryAfter *time.Duration,
	now time.Time,
) (nextAttemptAt time.Time, ok bool) {
	if p.MaxAttempts <= 0 ||
		p.InitialDelay <= 0 ||
		p.MaxDelay <= 0 ||
		attemptNumber <= 0 ||
		attemptNumber >= p.MaxAttempts {
		return time.Time{}, false
	}

	delay := p.InitialDelay

	for i := 1; i < attemptNumber && delay < p.MaxDelay; i++ {
		if delay > p.MaxDelay/2 {
			delay = p.MaxDelay
			break
		}

		delay *= 2
	}

	if delay > p.MaxDelay {
		delay = p.MaxDelay
	}

	// A valid Retry-After takes precedence, but remains bounded.
	if retryAfter != nil && *retryAfter > delay {
		delay = min(*retryAfter, p.MaxDelay)
	}

	return now.Add(delay), true
}
