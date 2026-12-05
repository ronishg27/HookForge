package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type LeaseRepository interface {
	RenewLease(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		leaseDuration time.Duration,
	) error
}

type LeaseManagingProcessor struct {
	repository      LeaseRepository
	processor       DeliveryProcessor
	leaseDuration   time.Duration
	renewalInterval time.Duration
}

func NewLeaseManagingProcessor(
	repository LeaseRepository,
	processor DeliveryProcessor,
	leaseDuration time.Duration,
	renewalInterval time.Duration,
) (*LeaseManagingProcessor, error) {
	if repository == nil {
		return nil, fmt.Errorf("lease repository is required")
	}

	if processor == nil {
		return nil, fmt.Errorf("delivery processor is required")
	}

	if leaseDuration <= 0 {
		return nil, fmt.Errorf("lease duration must be positive")
	}

	if renewalInterval <= 0 || renewalInterval >= leaseDuration {
		return nil, fmt.Errorf("renewal interval must be positive and less than lease duration")
	}

	return &LeaseManagingProcessor{
		repository:      repository,
		processor:       processor,
		leaseDuration:   leaseDuration,
		renewalInterval: renewalInterval,
	}, nil
}

func (p *LeaseManagingProcessor) Process(
	ctx context.Context,
	d delivery.Delivery,
) error {
	if d.ID == uuid.Nil || d.LeaseToken == nil || *d.LeaseToken == uuid.Nil {
		return fmt.Errorf("delivery must have a valid ID and lease token")
	}

	processCtx, cancelProcess := context.WithCancel(ctx)
	defer cancelProcess()

	renewCtx, cancelRenew := context.WithCancel(processCtx)

	renewErrors := make(chan error, 1)
	renewDone := make(chan struct{})

	go p.renewLease(
		renewCtx,
		cancelProcess,
		d.ID,
		*d.LeaseToken,
		renewErrors,
		renewDone,
	)

	processErr := p.processor.Process(processCtx, d)

	// Stop renewal before returning from the processor

	cancelRenew()
	<-renewDone

	select {
	case renewErr := <-renewErrors:
		return fmt.Errorf("delivery lease renewal failed: %w", renewErr)

	default:
		return processErr
	}

}

func (p *LeaseManagingProcessor) renewLease(
	ctx context.Context,
	cancelProcess context.CancelFunc,
	deliveryID uuid.UUID,
	leaseToken uuid.UUID,
	renewErrors chan<- error,
	done chan<- struct{},
) {
	defer close(done)

	ticker := time.NewTicker(p.renewalInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			renewCtx, cancel := context.WithTimeout(ctx, p.renewalInterval)

			err := p.repository.RenewLease(renewCtx, deliveryID, leaseToken, p.leaseDuration)

			cancel()

			if err != nil {
				// Cancellation caused by normal processor completion
				// must not be treated as a lease renewal failure.
				if ctx.Err() != nil {
					return
				}
				renewErrors <- err
				cancelProcess()
				return
			}
		}
	}
}
