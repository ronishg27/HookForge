package ingestion

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronishg27/HookForge/internal/event"
)

const statusAccepted = "accepted"

type Service struct {
	uow UnitOfWork
}

func NewService(uow UnitOfWork) *Service {
	return &Service{
		uow: uow,
	}
}

func (s *Service) IngestEvent(
	ctx context.Context,
	input *IngestEventInput,
) (*IngestEventResult, error) {
	requestHash, err := validateInput(input)

	if err != nil {
		return nil, err
	}

	var idempotencyKey *string
	var storedHash []byte

	if input.IdempotencyKey != "" {
		key := input.IdempotencyKey
		idempotencyKey = &key
		storedHash = requestHash
	}

	e := &event.Event{
		ID:             uuid.New(),
		TenantID:       input.TenantID,
		EventType:      input.EventType,
		Payload:        input.Payload,
		IdempotencyKey: idempotencyKey,
		RequestHash:    storedHash,
	}

	result := &IngestEventResult{}

	err = s.uow.WithinTransaction(ctx, func(tx Transaction) error {
		if idempotencyKey != nil {
			existing, lookupErr := tx.GetEventByIdempotencyKey(
				ctx, input.TenantID, *idempotencyKey,
			)

			if lookupErr == nil {
				if existing == nil {
					return errors.New("idempotency lookup returned a nil event")
				}

				if !equalHashes(existing.RequestHash, requestHash) {
					return ErrIdempotencyConflict
				}

				count, err := tx.CountDeliveries(
					ctx, existing.TenantID, existing.ID,
				)

				if err != nil {
					return err
				}

				result = buildResult(existing, count)
				return nil
			}

			if !errors.Is(lookupErr, event.ErrNotFound) {
				return fmt.Errorf("check idempotency key: %w", lookupErr)
			}
		}
		if err := tx.CreateEvent(ctx, e); err != nil {
			return err
		}

		endpointIDs, err := tx.ListSubscribedEndpointIDs(
			ctx, input.TenantID, input.EventType,
		)

		if err != nil {
			return err
		}

		if err := tx.CreateDeliveries(
			ctx, input.TenantID, e.ID, endpointIDs,
		); err != nil {
			return err
		}

		result = buildResult(e, len(endpointIDs))
		return nil
	},
	)
	if err != nil {
		if idempotencyKey != nil && isIdempotencyUniqueViolation(err) {
			recovered, recoveryErr := s.findExistingResult(
				ctx,
				input.TenantID,
				*idempotencyKey,
				requestHash,
			)

			if recoveryErr == nil {
				return recovered, nil
			}

			if !errors.Is(recoveryErr, event.ErrNotFound) {
				return nil, fmt.Errorf("recover idempotent event: %w", recoveryErr)
			}
		}

		return nil, err
	}

	return result, nil
}

func buildResult(e *event.Event, deliveryCount int) *IngestEventResult {
	return &IngestEventResult{
		EventID:           e.ID,
		EventType:         e.EventType,
		Status:            statusAccepted,
		DeliveriesCreated: deliveryCount,
		CreatedAt:         e.CreatedAt,
	}
}

func equalHashes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func isIdempotencyUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError

	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == "23505" &&
		pgErr.ConstraintName == "uq_events_tenant_idempotency"
}

func (s *Service) findExistingResult(
	ctx context.Context,
	tenantID uuid.UUID,
	idempotencyKey string,
	requestHash []byte,
) (*IngestEventResult, error) {
	var result *IngestEventResult

	err := s.uow.WithinTransaction(ctx, func(tx Transaction) error {
		existing, err := tx.GetEventByIdempotencyKey(
			ctx,
			tenantID,
			idempotencyKey,
		)
		if err != nil {
			return err
		}

		if existing == nil {
			return errors.New("idempotency lookup returned a nil event")
		}

		if !equalHashes(existing.RequestHash, requestHash) {
			return ErrIdempotencyConflict
		}

		count, err := tx.CountDeliveries(
			ctx,
			existing.TenantID,
			existing.ID,
		)
		if err != nil {
			return err
		}

		result = buildResult(existing, count)
		return nil
	})

	if err != nil {
		return nil, err
	}

	return result, nil
}
