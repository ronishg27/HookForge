package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
)

type RuntimeRepository interface {
	DeliveryClaimer
	LeaseRepository
	ExpiredLeaseRecoverer
}

type RuntimeConfig struct {
	WorkerCount            int
	ChannelCapacity        int
	LeaseDuration          time.Duration
	LeaseRenewalInterval   time.Duration
	DispatcherPollInterval time.Duration
	RecoveryBatchSize      int
	RecoveryPollInterval   time.Duration
	ShutdownGracePeriod    time.Duration
	MaxDeliveryAttempts    int
}

type Runtime struct {
	dispatcher *Dispatcher
	pool       *Pool
	recovery   *RecoveryLoop
	jobs       chan Job

	shutdownGracePeriod time.Duration
	started             atomic.Bool
}

func (r *Runtime) Run(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("runtime context is required")
	}

	if !r.started.CompareAndSwap(false, true) {
		return fmt.Errorf("worker runtime can only be started once")
	}

	// Workers retain their context values but don't inherit the
	// application's shutdown cancellation. This allows graceful draining.
	workerCtx, cancelWorkers := context.WithCancel(
		context.WithoutCancel(ctx),
	)

	defer cancelWorkers()

	poolDone := make(chan struct{})
	dispatcherDone := make(chan struct{})
	recoveryDone := make(chan struct{})

	// Start consumers before the dispatcher begins producing jobs.
	go func() {
		defer close(poolDone)
		r.pool.Run(workerCtx, r.jobs)
	}()

	go func() {
		defer close(dispatcherDone)
		r.dispatcher.Run(ctx)
	}()

	go func() {
		defer close(recoveryDone)
		r.recovery.Run(ctx)
	}()

	slog.Info("worker runtime started")

	// Wait for the application's shutdown signal.
	<-ctx.Done()

	slog.Info("worker runtime shutting down")

	// Start the grace-period deadline immediately.
	shutdownCtx, cancelShutdown := context.WithTimeout(
		context.Background(),
		r.shutdownGracePeriod,
	)
	defer cancelShutdown()

	// Wait for both background components to stop.
	componentsDone := make(chan struct{})

	go func() {
		// Dispatcher stops claiming and closes the jobs channel.
		<-dispatcherDone
		// Recovery also stops immediately
		<-recoveryDone
		close(componentsDone)
	}()

	select {
	case <-componentsDone:
	// Dispatcher has closed the jobs channel.
	// Workers can now drain queued jobs.

	case <-shutdownCtx.Done():
		slog.Warn(
			"worker shutdown grace period expired while stopping components",
			"grace_period", r.shutdownGracePeriod,
		)

		cancelWorkers()

		// Repository operations must respect their contexts.
		// Wait for the dispatcher to close the jobs channel.
		<-dispatcherDone
		<-recoveryDone
		<-poolDone

		return fmt.Errorf(
			"worker runtime exceeded shutdown grace period of %s",
			r.shutdownGracePeriod,
		)
	}

	select {
	case <-poolDone:
		slog.Info("worker runtime stopped gracefully")
		return nil

	case <-shutdownCtx.Done():
		slog.Warn(
			"worker shutdown grace period expired",
			"grace_period", r.shutdownGracePeriod,
		)

		// Cancel active processing. Queued jobs will be released
		// without starting new delivery attempts.
		cancelWorkers()

		<-poolDone

		return fmt.Errorf(
			"worker runtime exceeded shutdown grace period of %s",
			r.shutdownGracePeriod,
		)
	}
}

func NewRuntime(
	repository RuntimeRepository,
	processor DeliveryProcessor,
	cfg RuntimeConfig,
) (*Runtime, error) {

	if repository == nil {
		return nil, fmt.Errorf("runtime repository is required")
	}

	if processor == nil {
		return nil, fmt.Errorf("delivery processor is required")
	}

	if cfg.ChannelCapacity <= 0 {
		return nil, fmt.Errorf("channel capacity must be positive")
	}

	if cfg.ShutdownGracePeriod <= 0 {
		return nil, fmt.Errorf("shutdown grace period must be positive")
	}

	if cfg.MaxDeliveryAttempts <= 0 {
		return nil, fmt.Errorf("max delivery attempts must be positive")
	}

	jobs := make(chan Job, cfg.ChannelCapacity)

	leaseProcessor, err := NewLeaseManagingProcessor(
		repository,
		processor,
		cfg.LeaseDuration,
		cfg.LeaseRenewalInterval,
	)

	if err != nil {
		return nil, fmt.Errorf("create lease managing processor: %w", err)
	}

	dispatcher, err := NewDispatcher(
		repository,
		jobs,
		cfg.WorkerCount,
		cfg.LeaseDuration,
		cfg.DispatcherPollInterval,
	)

	if err != nil {
		return nil, fmt.Errorf("create dispatcher: %w", err)
	}

	recovery, err := NewRecoveryLoop(
		repository,
		cfg.RecoveryBatchSize,
		cfg.RecoveryPollInterval,
		cfg.MaxDeliveryAttempts,
	)

	if err != nil {
		return nil, fmt.Errorf("create recovery loop: %w", err)
	}

	pool, err := NewPool(cfg.WorkerCount, leaseProcessor)
	if err != nil {
		return nil, fmt.Errorf("create worker pool: %w", err)
	}

	return &Runtime{
		dispatcher:          dispatcher,
		pool:                pool,
		recovery:            recovery,
		jobs:                jobs,
		shutdownGracePeriod: cfg.ShutdownGracePeriod,
	}, nil
}
