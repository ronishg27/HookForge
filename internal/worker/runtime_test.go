package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type runtimeTestRepository struct {
	deliveries []delivery.Delivery
}

func (r *runtimeTestRepository) ClaimReady(
	_ context.Context,
	limit int,
	_ time.Duration,
) ([]delivery.Delivery, error) {
	count := min(limit, len(r.deliveries))

	claimed := append(
		[]delivery.Delivery(nil),
		r.deliveries[:count]...,
	)

	r.deliveries = r.deliveries[count:]

	return claimed, nil
}

func (r *runtimeTestRepository) RenewLease(
	context.Context,
	uuid.UUID,
	uuid.UUID,
	time.Duration,
) error {
	return nil
}

func (r *runtimeTestRepository) RecoverExpiredLeases(
	context.Context,
	int,
	int,
) (int, error) {
	return 0, nil
}

type runtimeBlockingProcessor struct {
	started chan struct{}
	release chan struct{}
}

func (p *runtimeBlockingProcessor) Process(
	ctx context.Context,
	_ delivery.Delivery,
) error {
	select {
	case p.started <- struct{}{}:
	default:
	}

	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func newRuntimeTestConfig() RuntimeConfig {
	return RuntimeConfig{
		WorkerCount:            2,
		ChannelCapacity:        5,
		LeaseDuration:          100 * time.Millisecond,
		LeaseRenewalInterval:   20 * time.Millisecond,
		DispatcherPollInterval: time.Hour,
		RecoveryBatchSize:      100,
		RecoveryPollInterval:   time.Hour,
		ShutdownGracePeriod:    time.Second,
		MaxDeliveryAttempts:    8,
	}
}

func TestRuntime_Run_GracefulShutdown(t *testing.T) {
	token := uuid.New()

	repository := &runtimeTestRepository{
		deliveries: []delivery.Delivery{
			{
				ID:         uuid.New(),
				Status:     delivery.StatusProcessing,
				LeaseToken: &token,
			},
		},
	}

	processor := &runtimeBlockingProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	runtime, err := NewRuntime(
		repository,
		processor,
		newRuntimeTestConfig(),
	)
	if err != nil {
		t.Fatalf("create runtime: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)

	go func() {
		result <- runtime.Run(ctx)
	}()

	select {
	case <-processor.started:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("processor did not start")
	}

	// Signal shutdown while processing is still active.
	cancel()

	// Let the active delivery finish during the grace period.
	close(processor.release)

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("expected graceful shutdown, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runtime did not shut down gracefully")
	}
}

func TestRuntime_Run_ForcesShutdownAfterGracePeriod(t *testing.T) {
	token := uuid.New()

	repository := &runtimeTestRepository{
		deliveries: []delivery.Delivery{
			{
				ID:         uuid.New(),
				Status:     delivery.StatusProcessing,
				LeaseToken: &token,
			},
		},
	}

	processor := &runtimeBlockingProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	cfg := newRuntimeTestConfig()
	cfg.ShutdownGracePeriod = 50 * time.Millisecond

	runtime, err := NewRuntime(repository, processor, cfg)
	if err != nil {
		t.Fatalf("create runtime: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)

	go func() {
		result <- runtime.Run(ctx)
	}()

	select {
	case <-processor.started:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("processor did not start")
	}

	// Leave the processor blocked. It should be cancelled when
	// the shutdown grace period expires.
	cancel()

	select {
	case err := <-result:
		if err == nil || errors.Is(err, context.Canceled) {
			t.Fatalf("expected shutdown grace-period error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runtime did not stop after grace period")
	}
}

func TestRuntime_Run_CannotStartTwice(t *testing.T) {
	repository := &runtimeTestRepository{}
	processor := &runtimeBlockingProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	runtime, err := NewRuntime(
		repository,
		processor,
		newRuntimeTestConfig(),
	)
	if err != nil {
		t.Fatalf("create runtime: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})

	go func() {
		defer close(done)
		_ = runtime.Run(ctx)
	}()

	// The runtime may take a moment to enter Run.
	deadline := time.Now().Add(time.Second)
	for !runtime.started.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if !runtime.started.Load() {
		cancel()
		t.Fatal("runtime did not start")
	}

	if err := runtime.Run(context.Background()); err == nil {
		t.Fatal("expected second Run call to be rejected")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runtime did not stop")
	}
}
