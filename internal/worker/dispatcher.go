package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ronishg27/HookForge/internal/delivery"
)

type DeliveryClaimer interface {
	ClaimReady(
		ctx context.Context,
		limit int,
		leaseDuration time.Duration,
	) ([]delivery.Delivery, error)
}

type Dispatcher struct {
	repository    DeliveryClaimer
	jobs          chan<- Job
	maxInFlight   int
	leaseDuration time.Duration
	pollInterval  time.Duration

	reservations chan struct{}
	closeOnce    sync.Once
}

func NewDispatcher(
	repository DeliveryClaimer,
	jobs chan<- Job,
	maxInFlight int,
	leaseDuration time.Duration,
	pollInterval time.Duration,
) (*Dispatcher, error) {
	if repository == nil {
		return nil, fmt.Errorf("delivery repository is required")
	}

	if jobs == nil {
		return nil, fmt.Errorf("jobs channel is required")
	}

	if maxInFlight <= 0 {
		return nil, fmt.Errorf("maximum in-flight deliveries must be positive")
	}

	if cap(jobs) < maxInFlight {
		return nil, fmt.Errorf("jobs channel capacity must be at least maximum in-flight deliveries")
	}

	if leaseDuration <= 0 {
		return nil, fmt.Errorf("lease duration must be positive")
	}

	if pollInterval <= 0 {
		return nil, fmt.Errorf("poll interval must be positive")
	}

	return &Dispatcher{
		repository:    repository,
		jobs:          jobs,
		maxInFlight:   maxInFlight,
		leaseDuration: leaseDuration,
		pollInterval:  pollInterval,
		reservations:  make(chan struct{}, maxInFlight),
	}, nil
}

func (d *Dispatcher) Run(ctx context.Context) {
	defer d.closeOnce.Do(func() {
		close(d.jobs)
	})

	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}

		d.dispatchOnce(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) dispatchOnce(ctx context.Context) {
	available := d.maxInFlight - len(d.reservations)

	if available <= 0 || ctx.Err() != nil {
		return
	}

	// Reserve capacity before claiming deliveries.
	for i := range available {
		select {
		case d.reservations <- struct{}{}:
		case <-ctx.Done():
			d.releaseReservations(i)
			return
		}
	}

	deliveries, err := d.repository.ClaimReady(
		ctx,
		available,
		d.leaseDuration,
	)
	if err != nil {
		d.releaseReservations(available)

		if ctx.Err() == nil {
			slog.Error(
				"failed to claim deliveries",
				"error", err,
			)
		}

		return
	}

	if len(deliveries) > available {
		d.releaseReservations(available)

		slog.Error(
			"delivery repository exceeded claim limit",
			"requested", available,
			"returned", len(deliveries),
		)

		return
	}

	// Release reservations for slots that weren't claimed.
	d.releaseReservations(available - len(deliveries))

	for _, item := range deliveries {
		var once sync.Once

		job := Job{
			Delivery: item,
			release: func() {
				once.Do(func() {
					<-d.reservations
				})
			},
		}

		// Channel capacity was validated against maxInFlight.
		// Therefore, these reserved jobs can be enqueued without
		// waiting for additional worker capacity.
		d.jobs <- job
	}
}

func (d *Dispatcher) releaseReservations(count int) {
	for range count {
		<-d.reservations
	}
}
