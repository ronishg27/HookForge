package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeExpiredLeaseRecoverer struct {
	mu          sync.Mutex
	calls       int
	limits      []int
	maxAttempts []int
	err         error
	called      chan struct{}
}

func (f *fakeExpiredLeaseRecoverer) RecoverExpiredLeases(
	_ context.Context,
	limit int,
	maxAttempts int,
) (int, error) {
	f.mu.Lock()
	f.calls++
	f.limits = append(f.limits, limit)
	f.maxAttempts = append(f.maxAttempts, maxAttempts)
	f.mu.Unlock()

	if f.called != nil {
		select {
		case f.called <- struct{}{}:
		default:
		}
	}

	if f.err != nil {
		return 0, f.err
	}

	return 0, nil
}

func TestNewRecoveryLoop_InvalidInputs(t *testing.T) {
	repository := &fakeExpiredLeaseRecoverer{}

	tests := []struct {
		name         string
		repository   ExpiredLeaseRecoverer
		batchSize    int
		pollInterval time.Duration
		maxAttempts  int
	}{
		{
			name:         "NilRepository",
			batchSize:    100,
			pollInterval: 5 * time.Second,
			maxAttempts:  8,
		},
		{
			name:         "ZeroBatchSize",
			repository:   repository,
			batchSize:    0,
			pollInterval: 5 * time.Second,
			maxAttempts:  8,
		},
		{
			name:         "NegativeBatchSize",
			repository:   repository,
			batchSize:    -1,
			pollInterval: 5 * time.Second,
			maxAttempts:  8,
		},
		{
			name:        "ZeroPollInterval",
			repository:  repository,
			batchSize:   100,
			maxAttempts: 8,
		},
		{
			name:         "NegativePollInterval",
			repository:   repository,
			batchSize:    100,
			pollInterval: -time.Second,
			maxAttempts:  8,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewRecoveryLoop(
				tt.repository,
				tt.batchSize,
				tt.pollInterval,
				tt.maxAttempts,
			)

			if err == nil {
				t.Fatal("expected constructor validation error")
			}
		})
	}
}

func TestRecoveryLoop_Run_RecoversImmediately(t *testing.T) {
	repository := &fakeExpiredLeaseRecoverer{
		called: make(chan struct{}, 1),
	}

	loop, err := NewRecoveryLoop(
		repository,
		100,
		time.Hour,
		8,
	)
	if err != nil {
		t.Fatalf("create recovery loop: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		loop.Run(ctx)
	}()

	select {
	case <-repository.called:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("expected immediate recovery call")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recovery loop did not stop after cancellation")
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if repository.calls != 1 {
		t.Errorf("expected 1 recovery call, got %d", repository.calls)
	}

	if repository.limits[0] != 100 {
		t.Errorf("expected batch size 100, got %d", repository.limits[0])
	}
}

func TestRecoveryLoop_Run_PollsPeriodically(t *testing.T) {
	repository := &fakeExpiredLeaseRecoverer{
		called: make(chan struct{}, 10),
	}

	loop, err := NewRecoveryLoop(
		repository,
		50,
		20*time.Millisecond,
		8,
	)
	if err != nil {
		t.Fatalf("create recovery loop: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		loop.Run(ctx)
	}()

	for i := 0; i < 3; i++ {
		select {
		case <-repository.called:
		case <-time.After(time.Second):
			cancel()
			t.Fatalf("expected recovery call %d", i+1)
		}
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recovery loop did not stop")
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if repository.calls < 3 {
		t.Errorf("expected at least 3 recovery calls, got %d", repository.calls)
	}

	for _, limit := range repository.limits {
		if limit != 50 {
			t.Errorf("expected batch size 50, got %d", limit)
		}
	}
}

func TestRecoveryLoop_Run_ContinuesAfterRepositoryError(t *testing.T) {
	repository := &fakeExpiredLeaseRecoverer{
		err:    errors.New("database unavailable"),
		called: make(chan struct{}, 10),
	}

	loop, err := NewRecoveryLoop(
		repository,
		100,
		20*time.Millisecond,
		8,
	)
	if err != nil {
		t.Fatalf("create recovery loop: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		loop.Run(ctx)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-repository.called:
		case <-time.After(time.Second):
			cancel()
			t.Fatalf("expected recovery attempt %d", i+1)
		}
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("recovery loop did not stop")
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if repository.calls < 2 {
		t.Errorf("expected recovery to continue after errors, got %d calls", repository.calls)
	}
}
