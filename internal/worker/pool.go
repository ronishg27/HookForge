package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

type Pool struct {
	workerCount int
	processor   DeliveryProcessor
}

func NewPool(workerCount int, processor DeliveryProcessor) (*Pool, error) {
	if workerCount <= 0 {
		return nil, fmt.Errorf("worker count must be positive")
	}

	if processor == nil {
		return nil, fmt.Errorf("delivery processor is required")
	}

	return &Pool{
		workerCount: workerCount,
		processor:   processor,
	}, nil
}

func (p *Pool) Run(
	ctx context.Context,
	jobs <-chan Job,
) {
	var wg sync.WaitGroup

	for i := 0; i < p.workerCount; i++ {
		wg.Add(1)

		go func(workerID int) {
			defer wg.Done()
			p.worker(ctx, workerID, jobs)
		}(i + 1)
	}

	wg.Wait()
}

func (p *Pool) worker(
	ctx context.Context,
	workerID int,
	jobs <-chan Job,
) {
	for job := range jobs {
		// After the shutdown deadline, don't start queued work.
		// Release its reservation so no capacity is left held.
		if ctx.Err() != nil {
			job.done()
			continue
		}

		func() {
			defer job.done()

			if err := p.processor.Process(ctx, job.Delivery); err != nil &&
				!errors.Is(err, context.Canceled) {
				slog.Error(
					"delivery processing failed",
					"worker_id", workerID,
					"delivery_id", job.Delivery.ID,
					"error", err,
				)
			}
		}()
	}
}
