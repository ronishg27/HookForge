package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

type ExpiredLeaseRecoverer interface {
	RecoverExpiredLeases(
		ctx context.Context,
		limit int,
		maxAttempts int,
	) (int, error)
}

type RecoveryLoop struct {
	repository   ExpiredLeaseRecoverer
	batchSize    int
	pollInterval time.Duration
	maxAttempts  int
}

func NewRecoveryLoop(
	repository ExpiredLeaseRecoverer,
	batchSize int,
	pollInterval time.Duration,
	maxAttempts int,
) (*RecoveryLoop, error) {
	if repository == nil {
		return nil, fmt.Errorf("recovery repository is required")
	}

	if batchSize <= 0 {
		return nil, fmt.Errorf("recovery batch size must be positive")
	}

	if pollInterval <= 0 {
		return nil, fmt.Errorf("recovery polling interval must be positive")
	}

	if maxAttempts <= 0 {
		return nil, fmt.Errorf("maxAttempts must be positive")
	}

	return &RecoveryLoop{
		repository:   repository,
		batchSize:    batchSize,
		pollInterval: pollInterval,
		maxAttempts:  maxAttempts,
	}, nil
}

func (r *RecoveryLoop) Run(ctx context.Context) {
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()

	// Recover expired deliveries immediately during startup.
	r.recover(ctx)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			r.recover(ctx)
		}
	}
}

func (r *RecoveryLoop) recover(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	recovered, err := r.repository.RecoverExpiredLeases(
		ctx,
		r.batchSize,
		r.maxAttempts,
	)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error(
				"failed to recover expired delivery leases",
				"error", err,
			)
		}
		return
	}

	if recovered > 0 {
		slog.Info(
			"recovered expired delivery leases",
			"count", recovered,
		)
	}
}
