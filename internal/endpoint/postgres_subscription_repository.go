package endpoint

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronishg27/HookForge/internal/database"
)

type PostgresSubscriptionRepository struct {
	db       database.Querier
	beginner database.Beginner
}

var _ SubscriptionRepository = (*PostgresSubscriptionRepository)(nil)

func NewPostgresSubscriptionRepository(
	db database.Querier,
	beginner database.Beginner,
) *PostgresSubscriptionRepository {
	return &PostgresSubscriptionRepository{
		db:       db,
		beginner: beginner,
	}
}

// Add implements [SubscriptionRepository].
func (p *PostgresSubscriptionRepository) Add(ctx context.Context, subscription *EndpointSubscription) error {
	query := `
		INSERT INTO endpoint_subscriptions (
			id,
			tenant_id,
			endpoint_id,
			event_type
		)
		VALUES ($1, $2, $3, $4)
		RETURNING created_at
`

	err := p.db.QueryRow(
		ctx,
		query,
		subscription.ID,
		subscription.TenantID,
		subscription.EndpointID,
		subscription.EventType,
	).Scan(&subscription.CreatedAt)

	if err != nil {
		return fmt.Errorf(
			"add endpoint subscription: %w",
			translateSubscriptionError(err),
		)
	}

	return nil
}

// ListByEndpointID implements [SubscriptionRepository].
func (p *PostgresSubscriptionRepository) ListByEndpointID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) ([]EndpointSubscription, error) {
	query := `
		SELECT
			id,
			tenant_id,
			endpoint_id,
			event_type,
			created_at
		FROM endpoint_subscriptions
		WHERE tenant_id = $1
		  AND endpoint_id = $2
		ORDER BY created_at ASC, id ASC
	`
	rows, err := p.db.Query(ctx, query, tenantID, endpointID)
	if err != nil {
		return nil, fmt.Errorf("list endpoint subscriptions: %w", err)
	}
	defer rows.Close()

	subscriptions := make([]EndpointSubscription, 0)

	for rows.Next() {
		var subscription EndpointSubscription

		if err := rows.Scan(
			&subscription.ID,
			&subscription.TenantID,
			&subscription.EndpointID,
			&subscription.EventType,
			&subscription.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan endpoint subscription: %w", err)
		}

		subscriptions = append(subscriptions, subscription)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate endpoint subscriptions: %w", err)
	}

	return subscriptions, nil
}

// Remove implements [SubscriptionRepository].
func (p *PostgresSubscriptionRepository) Remove(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, eventType string) error {
	tag, err := p.db.Exec(
		ctx,
		`
		DELETE FROM endpoint_subscriptions
		WHERE tenant_id = $1
		  AND endpoint_id = $2
		  AND event_type = $3
		`,
		tenantID,
		endpointID,
		eventType,
	)

	if err != nil {
		return fmt.Errorf("remove endpoint subscription: %w", err)

	}

	if tag.RowsAffected() == 0 {
		return ErrSubscriptionNotFound
	}

	return nil
}

// ReplaceAll implements [SubscriptionRepository].
func (p *PostgresSubscriptionRepository) ReplaceAll(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, eventTypes []string) error {
	tx, err := p.beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin subscription replacement: %w", err)
	}

	defer tx.Rollback(context.Background())

	// Confirm that the endpoint belongs to the specified tenant.
	var exists bool
	existsQuery := `SELECT EXISTS (
				SELECT 1
				FROM webhook_endpoints
				WHERE tenant_id = $1
				  AND id = $2
			)
`

	err = tx.QueryRow(ctx, existsQuery, tenantID, endpointID).Scan(&exists)

	if err != nil {
		return fmt.Errorf("check endpoint existence: %w", err)
	}

	if !exists {
		return ErrNotFound
	}

	deleteQuery := `
		DELETE FROM endpoint_subscriptions
		WHERE tenant_id = $1
		  AND endpoint_id = $2
	`

	_, err = tx.Exec(
		ctx, deleteQuery, tenantID, endpointID,
	)

	if err != nil {
		return fmt.Errorf("delete existing subscriptions: %w", err)
	}

	// insert the replacement subscriptions.
	insertQuery := `	INSERT INTO endpoint_subscriptions (
					id,
					tenant_id,
					endpoint_id,
					event_type
				)
				VALUES ($1, $2, $3, $4)
		`
	for _, eventType := range eventTypes {
		_, err := tx.Exec(ctx, insertQuery, uuid.New(), tenantID, endpointID, eventType)

		if err != nil {
			return fmt.Errorf("insert replacement subscription: %w", translateSubscriptionError(err))
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit subscription replacement: %w", err)
	}

	return nil
}

func translateSubscriptionError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case "23505": // unique_violation
		return ErrSubscriptionExists

	case "23503": // foreign_key_violation
		return ErrNotFound

	case "23514": // check_violation
		return ErrInvalidInput

	default:
		return err
	}
}
