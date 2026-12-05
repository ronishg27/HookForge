package event

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ronishg27/HookForge/internal/database"
)

type PostgresRepository struct {
	db database.Querier
}

func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{
		db: db,
	}
}

var _ Repository = (*PostgresRepository)(nil)

func (r *PostgresRepository) Create(
	ctx context.Context,
	event *Event,
) error {
	query := `
        INSERT INTO events (
            id,
            tenant_id,
            event_type,
            payload,
            idempotency_key,
            request_hash
        )
        VALUES ($1, $2, $3, $4, $5, $6)
        RETURNING created_at
    `

	err := r.db.QueryRow(
		ctx,
		query,
		event.ID,
		event.TenantID,
		event.EventType,
		event.Payload,
		event.IdempotencyKey,
		event.RequestHash,
	).Scan(&event.CreatedAt)

	if err != nil {
		return fmt.Errorf("create event: %w", err)
	}

	return nil
}

func (r *PostgresRepository) GetByID(
	ctx context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
) (*Event, error) {
	query := `
        SELECT
            id,
            tenant_id,
            event_type,
            payload,
            idempotency_key,
            request_hash,
            created_at
        FROM events
        WHERE tenant_id = $1
          AND id = $2
    `

	event := &Event{}

	err := r.db.QueryRow(ctx, query, tenantID, eventID).Scan(
		&event.ID,
		&event.TenantID,
		&event.EventType,
		&event.Payload,
		&event.IdempotencyKey,
		&event.RequestHash,
		&event.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get event by ID: %w", err)
	}

	return event, nil
}

func (r *PostgresRepository) GetByIdempotencyKey(
	ctx context.Context,
	tenantID uuid.UUID,
	idempotencyKey string,
) (*Event, error) {
	query := `
        SELECT
            id,
            tenant_id,
            event_type,
            payload,
            idempotency_key,
            request_hash,
            created_at
        FROM events
        WHERE tenant_id = $1
          AND idempotency_key = $2
    `

	event := &Event{}

	err := r.db.QueryRow(
		ctx,
		query,
		tenantID,
		idempotencyKey,
	).Scan(
		&event.ID,
		&event.TenantID,
		&event.EventType,
		&event.Payload,
		&event.IdempotencyKey,
		&event.RequestHash,
		&event.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get event by idempotency key: %w", err)
	}

	return event, nil
}

func (r *PostgresRepository) ListByTenantID(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]Event, error) {
	query := `
        SELECT
            id,
            tenant_id,
            event_type,
            payload,
            idempotency_key,
            request_hash,
            created_at
        FROM events
        WHERE tenant_id = $1
        ORDER BY created_at DESC, id DESC
    `

	rows, err := r.db.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list events by tenant: %w", err)
	}
	defer rows.Close()

	events := make([]Event, 0)

	for rows.Next() {
		var event Event

		if err := rows.Scan(
			&event.ID,
			&event.TenantID,
			&event.EventType,
			&event.Payload,
			&event.IdempotencyKey,
			&event.RequestHash,
			&event.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}

	return events, nil
}
