package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type fakeLeaseRepository struct {
	mu     sync.Mutex
	calls  int
	err    error
	called chan struct{}
}

func (r *fakeLeaseRepository) RenewLease(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
	_ time.Duration,
) error {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()

	if r.called != nil {
		select {
		case r.called <- struct{}{}:
		default:
		}
	}

	return r.err
}

type controlledProcessor struct {
	started chan struct{}
	release chan struct{}
}

func (p *controlledProcessor) Process(
	ctx context.Context,
	_ delivery.Delivery,
) error {
	close(p.started)

	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func validLeasedDelivery() delivery.Delivery {
	token := uuid.New()

	return delivery.Delivery{
		ID:         uuid.New(),
		Status:     delivery.StatusProcessing,
		LeaseToken: &token,
	}
}

func TestNewLeaseManagingProcessor_InvalidInputs(t *testing.T) {
	repository := &fakeLeaseRepository{}
	processor := &controlledProcessor{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}

	tests := []struct {
		name            string
		repository      LeaseRepository
		processor       DeliveryProcessor
		leaseDuration   time.Duration
		renewalInterval time.Duration
	}{
		{
			name:            "NilRepository",
			processor:       processor,
			leaseDuration:   30 * time.Second,
			renewalInterval: 10 * time.Second,
		},
		{
			name:            "NilProcessor",
			repository:      repository,
			leaseDuration:   30 * time.Second,
			renewalInterval: 10 * time.Second,
		},
		{
			name:            "ZeroLease",
			repository:      repository,
			processor:       processor,
			renewalInterval: 10 * time.Second,
		},
		{
			name:          "ZeroRenewalInterval",
			repository:    repository,
			processor:     processor,
			leaseDuration: 30 * time.Second,
		},
		{
			name:            "RenewalNotLessThanLease",
			repository:      repository,
			processor:       processor,
			leaseDuration:   10 * time.Second,
			renewalInterval: 10 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewLeaseManagingProcessor(
				tt.repository,
				tt.processor,
				tt.leaseDuration,
				tt.renewalInterval,
			)

			if err == nil {
				t.Fatal("expected constructor validation error")
			}
		})
	}
}

func TestLeaseManagingProcessor_RenewsLease(t *testing.T) {
	repository := &fakeLeaseRepository{
		called: make(chan struct{}, 5),
	}

	processor := &controlledProcessor{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}

	manager, err := NewLeaseManagingProcessor(
		repository,
		processor,
		100*time.Millisecond,
		10*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("create lease manager: %v", err)
	}

	result := make(chan error, 1)

	go func() {
		result <- manager.Process(
			context.Background(),
			validLeasedDelivery(),
		)
	}()

	select {
	case <-processor.started:
	case <-time.After(time.Second):
		t.Fatal("processor did not start")
	}

	select {
	case <-repository.called:
	case <-time.After(time.Second):
		t.Fatal("lease was not renewed")
	}

	close(processor.release)

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("process delivery: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("processor did not finish")
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if repository.calls == 0 {
		t.Error("expected at least one lease renewal")
	}
}

func TestLeaseManagingProcessor_CancelsOnLeaseLoss(t *testing.T) {
	repository := &fakeLeaseRepository{
		err:    delivery.ErrLeaseLost,
		called: make(chan struct{}, 1),
	}

	processor := &controlledProcessor{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}

	manager, err := NewLeaseManagingProcessor(
		repository,
		processor,
		100*time.Millisecond,
		10*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("create lease manager: %v", err)
	}

	result := make(chan error, 1)

	go func() {
		result <- manager.Process(
			context.Background(),
			validLeasedDelivery(),
		)
	}()

	select {
	case <-processor.started:
	case <-time.After(time.Second):
		t.Fatal("processor did not start")
	}

	select {
	case err := <-result:
		if !errors.Is(err, delivery.ErrLeaseLost) {
			t.Fatalf("expected ErrLeaseLost, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("processor was not cancelled after lease loss")
	}
}
