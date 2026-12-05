package ingestion

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/event"
)

type PostgresUnitOfWork struct {
	pool *pgxpool.Pool
}

func NewPostgresUnitOfWork(pool *pgxpool.Pool) *PostgresUnitOfWork {
	return &PostgresUnitOfWork{pool: pool}
}

func (u *PostgresUnitOfWork) WithinTransaction(
	ctx context.Context,
	fn func(Transaction) error,
) error {
	tx, err := u.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin ingestion transaction: %w", err)

	}

	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	transaction := &postgresTransaction{
		tx: tx,
	}

	if err := fn(transaction); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit ingestion transaction: %w", err)
	}

	return nil
}

type postgresTransaction struct {
	tx pgx.Tx
}

func (t *postgresTransaction) GetEventByIdempotencyKey(
	ctx context.Context,
	tenantID uuid.UUID,
	key string,

) (*event.Event, error) {
	var e event.Event

	err := t.tx.QueryRow(
		ctx,
		`SELECT id, tenant_id, event_type, payload,
		  		idempotency_key, request_hash, created_at
		FROM events
		WHERE tenant_id = $1 AND idempotency_key = $2`,
		tenantID, key,
	).Scan(
		&e.ID,
		&e.TenantID,
		&e.EventType,
		&e.Payload,
		&e.IdempotencyKey,
		&e.RequestHash,
		&e.CreatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, event.ErrNotFound
		}
		return nil, fmt.Errorf("find event by idempotency key: %w", err)
	}

	return &e, nil
}

func (t *postgresTransaction) CreateEvent(
	ctx context.Context,
	e *event.Event,
) error {
	err := t.tx.QueryRow(
		ctx, `
			INSERT INTO events (
			id, tenant_id, event_type, payload,
			idempotency_key, request_hash
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at
		`,
		e.ID,
		e.TenantID,
		e.EventType,
		e.Payload,
		e.IdempotencyKey,
		e.RequestHash,
	).Scan(&e.CreatedAt)

	if err != nil {
		return fmt.Errorf("create event: %w", err)
	}

	return nil
}

// ListSubscribedEndpointIDs implements [Transaction].
func (t *postgresTransaction) ListSubscribedEndpointIDs(ctx context.Context, tenantID uuid.UUID, eventType string) ([]uuid.UUID, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT s.endpoint_id
		FROM endpoint_subscriptions s
		JOIN webhook_endpoints e
		  ON e.tenant_id = s.tenant_id
		  AND e.id = s.endpoint_id
		WHERE s.tenant_id = $1
		  AND s.event_type = $2
		  AND e.is_active = TRUE
		ORDER BY s.endpoint_id
	`, tenantID, eventType)
	if err != nil {
		return nil, fmt.Errorf("list subscribed endpoints: %w", err)
	}
	defer rows.Close()

	endpointIDs := make([]uuid.UUID, 0)

	for rows.Next() {
		var endpointID uuid.UUID

		if err := rows.Scan(&endpointID); err != nil {
			return nil, fmt.Errorf("scan subscribed endpoint: %w", err)
		}

		endpointIDs = append(endpointIDs, endpointID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscribed endpoints: %w", err)
	}

	return endpointIDs, nil

}

// CreateDeliveries implements [Transaction].
func (t *postgresTransaction) CreateDeliveries(
	ctx context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
	endpointIDs []uuid.UUID,
) error {
	for _, endpointID := range endpointIDs {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO deliveries (
				id, tenant_id, event_id, endpoint_id
			)
			VALUES ($1, $2, $3, $4)
		`,
			uuid.New(),
			tenantID,
			eventID,
			endpointID,
		)
		if err != nil {
			return fmt.Errorf("create delivery for endpoint %s: %w", endpointID, err)
		}
	}

	return nil
}

// CountDeliveries implements [Transaction].
func (t *postgresTransaction) CountDeliveries(
	ctx context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
) (int, error) {
	var count int
	err := t.tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM deliveries
		WHERE tenant_id = $1 AND event_id = $2
	`, tenantID, eventID).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("count event deliveries: %w", err)
	}

	return count, nil
}
