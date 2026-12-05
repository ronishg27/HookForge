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

type trackingProcessor struct {
	mu        sync.Mutex
	active    int
	maxActive int
	processed int
	delay     time.Duration
}

func (p *trackingProcessor) Process(
	ctx context.Context,
	d delivery.Delivery,
) error {
	p.mu.Lock()
	p.active++

	if p.active > p.maxActive {
		p.maxActive = p.active
	}
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		p.active--
		p.processed++
		p.mu.Unlock()
	}()

	select {
	case <-time.After(p.delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestNewPool_Success(t *testing.T) {
	processor := &trackingProcessor{}

	pool, err := NewPool(5, processor)
	if err != nil {
		t.Fatalf("create worker pool: %v", err)
	}

	if pool.workerCount != 5 {
		t.Errorf("expected 5 workers, got %d", pool.workerCount)
	}
}

func TestNewPool_InvalidWorkerCount(t *testing.T) {
	processor := &trackingProcessor{}

	tests := []struct {
		name  string
		count int
	}{
		{"Zero", 0},
		{"Negative", -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPool(tt.count, processor)

			if err == nil {
				t.Fatal("expected worker count validation error")
			}
		})
	}
}

func TestNewPool_NilProcessor(t *testing.T) {
	_, err := NewPool(5, nil)

	if err == nil {
		t.Fatal("expected processor validation error")
	}
}

func TestPool_Run_ProcessesAllJobsWithinConcurrencyLimit(t *testing.T) {
	const (
		workerCount = 3
		jobCount    = 20
	)

	processor := &trackingProcessor{
		delay: 20 * time.Millisecond,
	}

	pool, err := NewPool(workerCount, processor)
	if err != nil {
		t.Fatalf("create worker pool: %v", err)
	}

	ctx := context.Background()
	jobs := make(chan Job, jobCount)

	for i := 0; i < jobCount; i++ {
		jobs <- Job{
			Delivery: delivery.Delivery{
				ID: uuid.New(),
			},
		}
	}

	close(jobs)

	pool.Run(ctx, jobs)

	processor.mu.Lock()
	defer processor.mu.Unlock()

	if processor.processed != jobCount {
		t.Errorf(
			"expected %d processed jobs, got %d",
			jobCount,
			processor.processed,
		)
	}

	if processor.maxActive > workerCount {
		t.Errorf(
			"expected maximum concurrency of %d, got %d",
			workerCount,
			processor.maxActive,
		)
	}

	if processor.maxActive < 2 {
		t.Errorf(
			"expected concurrent processing, maximum concurrency was %d",
			processor.maxActive,
		)
	}
}

type blockingProcessor struct {
	started chan struct{}
}

func (p *blockingProcessor) Process(
	ctx context.Context,
	_ delivery.Delivery,
) error {
	select {
	case p.started <- struct{}{}:
	default:
	}

	<-ctx.Done()
	return ctx.Err()
}
func TestPool_Run_CancelsActiveJobAndDrainsQueuedJobs(t *testing.T) {
	processor := &blockingProcessor{
		started: make(chan struct{}, 1),
	}

	pool, err := NewPool(1, processor)
	if err != nil {
		t.Fatalf("create worker pool: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	reservationReleased := make(chan struct{})

	jobs := make(chan Job, 2)

	jobs <- Job{
		Delivery: delivery.Delivery{
			ID: uuid.New(),
		},
		release: func() {
			close(reservationReleased)
		},
	}

	queuedReleased := make(chan struct{})

	jobs <- Job{
		Delivery: delivery.Delivery{
			ID: uuid.New(),
		},
		release: func() {
			close(queuedReleased)
		},
	}

	close(jobs)

	done := make(chan struct{})

	go func() {
		defer close(done)
		pool.Run(ctx, jobs)
	}()

	select {
	case <-processor.started:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("worker did not start processing")
	}

	cancel()

	select {
	case <-reservationReleased:
	case <-time.After(time.Second):
		t.Fatal("active job reservation was not released")
	}

	select {
	case <-queuedReleased:
	case <-time.After(time.Second):
		t.Fatal("queued job reservation was not released")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker pool did not drain and stop")
	}
}

type failingProcessor struct{}

func (p *failingProcessor) Process(
	context.Context,
	delivery.Delivery,
) error {
	return errors.New("simulated delivery failure")
}

func TestPool_Run_ContinuesAfterProcessingError(t *testing.T) {
	const jobCount = 5

	pool, err := NewPool(2, &failingProcessor{})
	if err != nil {
		t.Fatalf("create worker pool: %v", err)
	}

	jobs := make(chan Job, jobCount)

	for range jobCount {
		jobs <- Job{
			Delivery: delivery.Delivery{
				ID: uuid.New(),
			},
		}
	}

	close(jobs)

	// The pool should continue processing even when individual
	// jobs return errors.
	pool.Run(context.Background(), jobs)
}
