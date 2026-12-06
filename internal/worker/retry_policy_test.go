package worker

import (
	"errors"
	"testing"
	"time"
)

func TestNewRetryPolicy(t *testing.T) {
	tests := []struct {
		name         string
		maxAttempts  int
		initialDelay time.Duration
		maxDelay     time.Duration
		wantErr      bool
	}{
		{"valid", 8, 5 * time.Second, time.Hour, false},
		{"zero attempts", 0, 5 * time.Second, time.Hour, true},
		{"negative attempts", -1, 5 * time.Second, time.Hour, true},
		{"zero initial delay", 8, 0, time.Hour, true},
		{"negative initial delay", 8, -time.Second, time.Hour, true},
		{"zero max delay", 8, time.Second, 0, true},
		{"initial exceeds max", 8, 2 * time.Second, time.Second, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewRetryPolicy(
				tt.maxAttempts,
				tt.initialDelay,
				tt.maxDelay,
			)

			if tt.wantErr && !errors.Is(err, ErrInvalidRetryPolicy) {
				t.Fatalf("expected ErrInvalidRetryPolicy, got %v", err)
			}

			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRetryPolicy_NextAttemptAt(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	policy, err := NewRetryPolicy(8, 5*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name          string
		attemptNumber int
		retryAfter    *time.Duration
		wantDelay     time.Duration
		wantRetry     bool
	}{
		{"first attempt", 1, nil, 5 * time.Second, true},
		{"second attempt", 2, nil, 10 * time.Second, true},
		{"third attempt", 3, nil, 20 * time.Second, true},
		{"fourth attempt", 4, nil, 40 * time.Second, true},
		{"delay capped", 5, nil, time.Minute, true},
		{"retry after takes precedence", 1, durationPointer(15 * time.Second), 15 * time.Second, true},
		{"retry after capped", 1, durationPointer(2 * time.Minute), time.Minute, true},
		{"retry after shorter than backoff", 2, durationPointer(3 * time.Second), 10 * time.Second, true},
		{"maximum attempts reached", 8, nil, 0, false},
		{"invalid attempt zero", 0, nil, 0, false},
		{"invalid negative attempt", -1, nil, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := policy.NextAttemptAt(
				tt.attemptNumber,
				tt.retryAfter,
				now,
			)

			if ok != tt.wantRetry {
				t.Fatalf("expected retry=%v, got %v", tt.wantRetry, ok)
			}

			if !ok {
				return
			}

			if got.Sub(now) != tt.wantDelay {
				t.Errorf("expected delay %v, got %v", tt.wantDelay, got.Sub(now))
			}
		})
	}
}

func TestRetryPolicy_NextAttemptAt_InvalidPolicy(t *testing.T) {
	policy := RetryPolicy{}

	_, ok := policy.NextAttemptAt(1, nil, time.Now())
	if ok {
		t.Fatal("expected invalid policy to reject retry")
	}
}

func durationPointer(value time.Duration) *time.Duration {
	return &value
}
