package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type fakeDeliveryClaimer struct {
	deliveries []delivery.Delivery
	err        error
	calls      int
	limits     []int
	called     chan struct{}
}

func (f *fakeDeliveryClaimer) ClaimReady(
	_ context.Context,
	limit int,
	_ time.Duration,
) ([]delivery.Delivery, error) {
	f.calls++
	f.limits = append(f.limits, limit)

	if f.called != nil {
		select {
		case f.called <- struct{}{}:
		default:
		}
	}

	if f.err != nil {
		return nil, f.err
	}

	count := min(limit, len(f.deliveries))
	claimed := append([]delivery.Delivery(nil), f.deliveries[:count]...)
	f.deliveries = f.deliveries[count:]

	return claimed, nil
}

func newTestDeliveries(count int) []delivery.Delivery {
	deliveries := make([]delivery.Delivery, count)

	for i := range deliveries {
		deliveries[i] = delivery.Delivery{
			ID: uuid.New(),
		}
	}

	return deliveries
}

func TestNewDispatcher_InvalidInputs(t *testing.T) {
	repository := &fakeDeliveryClaimer{}
	jobs := make(chan Job, 5)

	tests := []struct {
		name          string
		repository    DeliveryClaimer
		jobs          chan Job
		maxInFlight   int
		leaseDuration time.Duration
		pollInterval  time.Duration
	}{
		{
			name:          "NilRepository",
			jobs:          jobs,
			maxInFlight:   5,
			leaseDuration: 30 * time.Second,
			pollInterval:  time.Second,
		},
		{
			name:          "NilJobsChannel",
			repository:    repository,
			maxInFlight:   5,
			leaseDuration: 30 * time.Second,
			pollInterval:  time.Second,
		},
		{
			name:          "ZeroInFlight",
			repository:    repository,
			jobs:          jobs,
			maxInFlight:   0,
			leaseDuration: 30 * time.Second,
			pollInterval:  time.Second,
		},
		{
			name:          "InsufficientChannelCapacity",
			repository:    repository,
			jobs:          make(chan Job, 2),
			maxInFlight:   5,
			leaseDuration: 30 * time.Second,
			pollInterval:  time.Second,
		},
		{
			name:          "InvalidLeaseDuration",
			repository:    repository,
			jobs:          jobs,
			maxInFlight:   5,
			leaseDuration: 0,
			pollInterval:  time.Second,
		},
		{
			name:          "InvalidPollInterval",
			repository:    repository,
			jobs:          jobs,
			maxInFlight:   5,
			leaseDuration: 30 * time.Second,
			pollInterval:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewDispatcher(
				tt.repository,
				tt.jobs,
				tt.maxInFlight,
				tt.leaseDuration,
				tt.pollInterval,
			)

			if err == nil {
				t.Fatal("expected dispatcher validation error")
			}
		})
	}
}

func TestDispatcher_DispatchOnce(t *testing.T) {
	expected := newTestDeliveries(3)

	repository := &fakeDeliveryClaimer{
		deliveries: expected,
	}

	jobs := make(chan Job, 3)

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		3,
		30*time.Second,
		time.Second,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	dispatcher.dispatchOnce(context.Background())

	if len(jobs) != 3 {
		t.Fatalf("expected 3 queued jobs, got %d", len(jobs))
	}

	if len(dispatcher.reservations) != 3 {
		t.Fatalf("expected 3 reservations, got %d", len(dispatcher.reservations))
	}

	expectedIDs := make(map[uuid.UUID]bool)

	for _, d := range expected {
		expectedIDs[d.ID] = true
	}

	for i := 0; i < 3; i++ {
		job := <-jobs

		if !expectedIDs[job.Delivery.ID] {
			t.Errorf("unexpected delivery ID %s", job.Delivery.ID)
		}

		job.done()
	}

	if len(dispatcher.reservations) != 0 {
		t.Errorf("expected all reservations released, got %d", len(dispatcher.reservations))
	}
}

func TestDispatcher_DispatchOnce_ReleasesUnusedReservations(t *testing.T) {
	repository := &fakeDeliveryClaimer{
		deliveries: newTestDeliveries(2),
	}

	jobs := make(chan Job, 5)

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		5,
		30*time.Second,
		time.Second,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	dispatcher.dispatchOnce(context.Background())

	if len(jobs) != 2 {
		t.Errorf("expected 2 queued jobs, got %d", len(jobs))
	}

	if len(dispatcher.reservations) != 2 {
		t.Errorf("expected 2 reservations, got %d", len(dispatcher.reservations))
	}

	for len(jobs) > 0 {
		job := <-jobs
		job.done()
	}

	if len(dispatcher.reservations) != 0 {
		t.Errorf("expected no remaining reservations, got %d", len(dispatcher.reservations))
	}
}

func TestDispatcher_DispatchOnce_RepositoryError(t *testing.T) {
	repository := &fakeDeliveryClaimer{
		err: errors.New("database unavailable"),
	}

	jobs := make(chan Job, 5)

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		5,
		30*time.Second,
		time.Second,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	dispatcher.dispatchOnce(context.Background())

	if len(jobs) != 0 {
		t.Errorf("expected no jobs, got %d", len(jobs))
	}

	if len(dispatcher.reservations) != 0 {
		t.Errorf("expected all reservations released, got %d", len(dispatcher.reservations))
	}
}

func TestDispatcher_DispatchOnce_RespectsInFlightLimit(t *testing.T) {
	repository := &fakeDeliveryClaimer{
		deliveries: newTestDeliveries(5),
	}

	jobs := make(chan Job, 2)

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		2,
		30*time.Second,
		time.Second,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	dispatcher.dispatchOnce(context.Background())

	if len(dispatcher.reservations) != 2 {
		t.Fatalf("expected 2 reservations, got %d", len(dispatcher.reservations))
	}

	dispatcher.dispatchOnce(context.Background())

	if repository.calls != 1 {
		t.Errorf("expected 1 claim call while capacity is full, got %d", repository.calls)
	}

	if repository.limits[0] != 2 {
		t.Errorf("expected claim limit 2, got %d", repository.limits[0])
	}

	for len(jobs) > 0 {
		job := <-jobs
		job.done()
	}

	dispatcher.dispatchOnce(context.Background())

	if repository.calls != 2 {
		t.Errorf("expected second claim after capacity release, got %d calls", repository.calls)
	}

	for len(jobs) > 0 {
		job := <-jobs
		job.done()
	}
}

func TestDispatcher_Run_ClosesJobsOnCancellation(t *testing.T) {
	repository := &fakeDeliveryClaimer{
		called: make(chan struct{}, 1),
	}

	jobs := make(chan Job, 2)

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		2,
		30*time.Second,
		time.Hour,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})

	go func() {
		defer close(done)
		dispatcher.Run(ctx)
	}()

	select {
	case <-repository.called:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("dispatcher did not perform initial poll")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dispatcher did not stop after cancellation")
	}

	_, open := <-jobs

	if open {
		t.Fatal("expected jobs channel to be closed")
	}
}

type notifyingProcessor struct {
	completed chan uuid.UUID
}

func (p *notifyingProcessor) Process(
	ctx context.Context,
	d delivery.Delivery,
) error {
	select {
	case p.completed <- d.ID:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestDispatcherAndPool_ReleasesReservationsAfterProcessing(t *testing.T) {
	deliveries := newTestDeliveries(2)

	repository := &fakeDeliveryClaimer{
		deliveries: deliveries,
	}

	jobs := make(chan Job, 2)

	processor := &notifyingProcessor{
		completed: make(chan uuid.UUID, 2),
	}

	pool, err := NewPool(2, processor)
	if err != nil {
		t.Fatalf("create worker pool: %v", err)
	}

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		2,
		30*time.Second,
		time.Hour,
	)
	if err != nil {
		t.Fatalf("create dispatcher: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	poolDone := make(chan struct{})
	go func() {
		defer close(poolDone)
		pool.Run(ctx, jobs)
	}()

	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		dispatcher.Run(ctx)
	}()

	// Both deliveries should be processed.
	for i := 0; i < 2; i++ {
		select {
		case <-processor.completed:
		case <-time.After(time.Second):
			t.Fatal("worker did not process expected delivery")
		}
	}

	// Wait until both workers execute their release callbacks.
	deadline := time.After(time.Second)

	for len(dispatcher.reservations) != 0 {
		select {
		case <-deadline:
			t.Fatalf(
				"expected all reservations released, got %d",
				len(dispatcher.reservations),
			)
		case <-time.After(time.Millisecond):
		}
	}

	cancel()

	select {
	case <-dispatcherDone:
	case <-time.After(time.Second):
		t.Fatal("dispatcher did not stop")
	}

	select {
	case <-poolDone:
	case <-time.After(time.Second):
		t.Fatal("worker pool did not stop")
	}

	if len(dispatcher.reservations) != 0 {
		t.Errorf(
			"expected no remaining reservations, got %d",
			len(dispatcher.reservations),
		)
	}
}
