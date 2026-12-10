package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ronishg27/HookForge/internal/database"
)

type PostgresRepository struct {
	db        database.Querier
	txStarter database.TxStarter
}

const maxResponseBodyBytes = 64 * 1024

// CompleteAttempt implements [Repository].
func (r *PostgresRepository) CompleteAttempt(
	ctx context.Context,
	attemptID uuid.UUID,
	result AttemptResult,
) error {
	if attemptID == uuid.Nil {
		return fmt.Errorf("%w: attempt ID is required", ErrInvalidInput)
	}

	if result.CompletedAt.IsZero() {
		return fmt.Errorf("%w: completion time is required", ErrInvalidInput)
	}

	if result.DurationMS < 0 {
		return fmt.Errorf("%w: duration cannot be negative", ErrInvalidInput)
	}

	if result.ResponseStatus != nil {
		if *result.ResponseStatus < 100 || *result.ResponseStatus > 599 {
			return fmt.Errorf("%w: invalid HTTP response status", ErrInvalidInput)
		}
	}

	if result.ResponseBody != nil {
		if len([]byte(*result.ResponseBody)) > maxResponseBodyBytes {
			return fmt.Errorf("%w: response body exceeds 64 KiB", ErrInvalidInput)
		}
	}

	if result.ResponseStatus == nil && result.ErrorMessage == nil {
		return fmt.Errorf("%w: an HTTP response status or error message is required", ErrInvalidInput)
	}

	var updatedID uuid.UUID

	err := r.db.QueryRow(ctx, `
		UPDATE delivery_attempts
		SET
			response_status = $2,
			response_body = $3,
			error_message = $4,
			duration_ms = $5,
			completed_at = $6
		WHERE id = $1
		  AND completed_at IS NULL
		RETURNING id
	`,
		attemptID,
		result.ResponseStatus,
		result.ResponseBody,
		result.ErrorMessage,
		result.DurationMS,
		result.CompletedAt,
	).Scan(&updatedID)

	if err == nil {
		return nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("complete delivery attempt: %w", err)
	}

	var exists bool

	err = r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM delivery_attempts
			WHERE id = $1
		)
	`, attemptID).Scan(&exists)

	if err != nil {
		return fmt.Errorf("check delivery attempt: %w", err)
	}

	if !exists {
		return ErrAttemptNotFound
	}

	return ErrAttemptAlreadyCompleted
}

// ClaimReady implements [Repository].
func (r *PostgresRepository) ClaimReady(ctx context.Context, limit int, leaseDuration time.Duration) ([]Delivery, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("%w: claim limit must be positive", ErrInvalidInput)
	}

	if leaseDuration <= 0 {
		return nil, fmt.Errorf("%w: lease duration must be positive", ErrInvalidInput)
	}

	rows, err := r.db.Query(ctx, `
			WITH candidates AS (
				SELECT id
				FROM deliveries
				WHERE status IN ('pending', 'retry_scheduled')
					AND next_attempt_at <= NOW()
				ORDER BY next_attempt_at, created_at, id
				LIMIT $1
				FOR UPDATE SKIP LOCKED
			)
			UPDATE deliveries AS d
			SET
				status = 'processing',
				lease_token = gen_random_uuid(),
				lease_expires_at = NOW() + ($2 * INTERVAL '1 second'),
				updated_at = NOW()
			FROM candidates
			WHERE d.id = candidates.id
			RETURNING
				d.id,
				d.tenant_id,
				d.event_id,
				d.endpoint_id,
				d.status,
				d.attempt_count,
				d.next_attempt_at,
				d.lease_token,
				d.lease_expires_at,
				d.completed_at,
				d.replay_of_delivery_id,
				d.created_at,
				d.updated_at
	`, limit, leaseDuration.Seconds())

	if err != nil {
		return nil, fmt.Errorf("claim ready deliveries: %w", err)
	}
	defer rows.Close()

	deliveries := make([]Delivery, 0)

	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, fmt.Errorf("scan claimed delivery: %w", err)
		}

		deliveries = append(deliveries, *d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed deliveries: %w", err)
	}

	return deliveries, nil
}

// Create implements [Repository].
func (r *PostgresRepository) Create(ctx context.Context, d *Delivery) error {
	err := r.db.QueryRow(ctx, `
		INSERT INTO deliveries (
			id,
			tenant_id,
			event_id,
			endpoint_id,
			replay_of_delivery_id
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING
			status,
			attempt_count,
			next_attempt_at,
			created_at,
			updated_at
	`,
		d.ID,
		d.TenantID,
		d.EventID,
		d.EndpointID,
		d.ReplayOfDeliveryID,
	).Scan(
		&d.Status,
		&d.AttemptCount,
		&d.NextAttemptAt,
		&d.CreatedAt,
		&d.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create delivery: %w", err)
	}
	return nil
}

// GetByID implements [Repository].
func (r *PostgresRepository) GetByID(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) (*Delivery, error) {
	d, err := scanDelivery(r.db.QueryRow(ctx, `
		SELECT
			id,
			tenant_id,
			event_id,
			endpoint_id,
			status,
			attempt_count,
			next_attempt_at,
			lease_token,
			lease_expires_at,
			completed_at,
			replay_of_delivery_id,
			created_at,
			updated_at
		FROM deliveries
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, deliveryID))

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}

		return nil, fmt.Errorf("get delivery: %w", err)
	}

	return d, nil
}

// MarkDelivered implements [Repository].
func (r *PostgresRepository) MarkDelivered(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, completedAt time.Time) error {

	if deliveryID == uuid.Nil || leaseToken == uuid.Nil {
		return fmt.Errorf("%w: delivery ID and lease token are required", ErrInvalidInput)
	}

	if completedAt.IsZero() {
		return fmt.Errorf("%w: completion time is required", ErrInvalidInput)
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE deliveries
		SET
			status = 'delivered',
			completed_at = $3,
			lease_token = NULL,
			lease_expires_at = NULL,
			updated_at = NOW()
		WHERE id = $1
		  AND lease_token = $2
		  AND status = 'processing'
		  AND lease_expires_at > NOW()
	`, deliveryID, leaseToken, completedAt)

	if err != nil {
		return fmt.Errorf("mark delivery as delivered: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}

	return nil

}

// MarkFailed implements [Repository].
func (r *PostgresRepository) MarkFailed(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, completedAt time.Time) error {
	if deliveryID == uuid.Nil || leaseToken == uuid.Nil {
		return fmt.Errorf("%w: delivery ID and lease token are required", ErrInvalidInput)
	}

	if completedAt.IsZero() {
		return fmt.Errorf("%w: completion time is required", ErrInvalidInput)
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE deliveries
		SET
			status = 'failed',
			completed_at = $3,
			lease_token = NULL,
			lease_expires_at = NULL,
			updated_at = NOW()
		WHERE id = $1
		  AND lease_token = $2
		  AND status = 'processing'
		  AND lease_expires_at > NOW()
	`, deliveryID, leaseToken, completedAt)

	if err != nil {
		return fmt.Errorf("mark delivery as failed: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}

	return nil
}

// RenewLease implements [Repository].
func (r *PostgresRepository) RenewLease(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, leaseDuration time.Duration) error {
	if deliveryID == uuid.Nil || leaseToken == uuid.Nil {
		return fmt.Errorf("%w: delivery ID and lease token are required", ErrInvalidInput)
	}

	if leaseDuration <= 0 {
		return fmt.Errorf("%w: lease duration must be positive", ErrInvalidInput)
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE deliveries
		SET
			lease_expires_at = NOW() + ($3 * INTERVAL '1 second'),
			updated_at = NOW()
		WHERE id = $1
		  AND lease_token = $2
		  AND status = 'processing'
		  AND lease_expires_at > NOW()
	`, deliveryID, leaseToken, leaseDuration.Seconds())

	if err != nil {
		return fmt.Errorf("renew delivery lease: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}

	return nil

}

// ScheduleRetry implements [Repository].
func (r *PostgresRepository) ScheduleRetry(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, nextAttemptAt time.Time) error {
	if deliveryID == uuid.Nil || leaseToken == uuid.Nil {
		return fmt.Errorf("%w: delivery ID and lease token are required", ErrInvalidInput)
	}

	if nextAttemptAt.IsZero() {
		return fmt.Errorf("%w: next attempt time is required", ErrInvalidInput)
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE deliveries
		SET
			status = 'retry_scheduled',
			next_attempt_at = $3,
			lease_token = NULL,
			lease_expires_at = NULL,
			updated_at = NOW()
		WHERE id = $1
		  AND lease_token = $2
		  AND status = 'processing'
		  AND lease_expires_at > NOW()
	`, deliveryID, leaseToken, nextAttemptAt)

	if err != nil {
		return fmt.Errorf("schedule delivery retry: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}

	return nil
}

func (r *PostgresRepository) StartAttempt(
	ctx context.Context,
	deliveryID uuid.UUID,
	leaseToken uuid.UUID,
) (*DeliveryAttempt, error) {
	if deliveryID == uuid.Nil || leaseToken == uuid.Nil {
		return nil, fmt.Errorf("%w: delivery ID and lease token are required", ErrInvalidInput)
	}

	attempt := &DeliveryAttempt{
		ID:         uuid.New(),
		DeliveryID: deliveryID,
	}

	err := r.db.QueryRow(ctx, `
		WITH updated_delivery AS (
			UPDATE deliveries
			SET
				attempt_count = attempt_count + 1,
				updated_at = NOW()
			WHERE id = $1
			  AND lease_token = $2
			  AND status = 'processing'
			  AND lease_expires_at > NOW()
			RETURNING id, attempt_count
		)
		INSERT INTO delivery_attempts (
			id,
			delivery_id,
			attempt_number
		)
		SELECT
			$3,
			id,
			attempt_count
		FROM updated_delivery
		RETURNING
			id,
			delivery_id,
			attempt_number,
			started_at
	`, deliveryID, leaseToken, attempt.ID).Scan(
		&attempt.ID,
		&attempt.DeliveryID,
		&attempt.AttemptNumber,
		&attempt.StartedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLeaseLost
		}

		return nil, fmt.Errorf("start delivery attempt: %w", err)
	}

	return attempt, nil
}

func (r *PostgresRepository) ListAttempts(
	ctx context.Context,
	tenantID uuid.UUID,
	deliveryID uuid.UUID,
) ([]DeliveryAttempt, error) {
	if tenantID == uuid.Nil || deliveryID == uuid.Nil {
		return nil, fmt.Errorf("%w: tenant ID and delivery ID are required", ErrInvalidInput)
	}

	var exists bool

	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM deliveries
			WHERE tenant_id = $1 AND id = $2
		)
	`, tenantID, deliveryID).Scan(&exists)

	if err != nil {
		return nil, fmt.Errorf("check delivery existence: %w", err)
	}

	if !exists {
		return nil, ErrNotFound
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			id,
			delivery_id,
			attempt_number,
			response_status,
			response_body,
			error_message,
			duration_ms,
			started_at,
			completed_at
		FROM delivery_attempts
		WHERE delivery_id = $1
		ORDER BY attempt_number ASC
	`, deliveryID)

	if err != nil {
		return nil, fmt.Errorf("list delivery attempts: %w", err)
	}
	defer rows.Close()

	attempts := make([]DeliveryAttempt, 0)

	for rows.Next() {
		var attempt DeliveryAttempt

		if err := rows.Scan(
			&attempt.ID,
			&attempt.DeliveryID,
			&attempt.AttemptNumber,
			&attempt.ResponseStatus,
			&attempt.ResponseBody,
			&attempt.ErrorMessage,
			&attempt.DurationMS,
			&attempt.StartedAt,
			&attempt.CompletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan delivery attempt: %w", err)
		}

		attempts = append(attempts, attempt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery attempts: %w", err)
	}

	return attempts, nil
}

func (r *PostgresRepository) RecoverExpiredLeases(
	ctx context.Context,
	limit int,
	maxAttempts int,
) (int, error) {
	if limit <= 0 {
		return 0, fmt.Errorf("%w: recovery limit must be positive", ErrInvalidInput)
	}

	if maxAttempts <= 0 {
		return 0, fmt.Errorf("%w: maxAttempts must be positive", ErrInvalidInput)
	}

	if r.txStarter == nil {
		return 0, fmt.Errorf("recovery requires a TxStarter; pass a *pgxpool.Pool or implement database.TxStarter")
	}

	tx, err := r.txStarter.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin recovery transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// First, select expired deliveries with their attempt counts
	// We need to lock them to prevent concurrent modifications
	rows, err := tx.Query(ctx, `
		SELECT id, attempt_count
		FROM deliveries
		WHERE status = 'processing'
		  AND lease_expires_at <= NOW()
		ORDER BY lease_expires_at, id
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`, limit)
	if err != nil {
		return 0, fmt.Errorf("select expired deliveries: %w", err)
	}

	type expiredDelivery struct {
		id           uuid.UUID
		attemptCount int
	}
	var expired []expiredDelivery
	for rows.Next() {
		var d expiredDelivery
		if err := rows.Scan(&d.id, &d.attemptCount); err != nil {
			return 0, fmt.Errorf("scan expired delivery: %w", err)
		}
		expired = append(expired, d)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate expired deliveries: %w", err)
	}
	rows.Close()

	if len(expired) == 0 {
		if err := tx.Commit(ctx); err != nil {
			return 0, fmt.Errorf("commit empty recovery: %w", err)
		}
		return 0, nil
	}

	// Update each delivery and its incomplete attempt atomically within the transaction
	// Use PostgreSQL NOW() for consistent timestamps across attempt and delivery updates
	recoveredCount := 0
	for _, d := range expired {
		// Mark the incomplete attempt as interrupted
		_, err = tx.Exec(ctx, `
			UPDATE delivery_attempts
			SET
				completed_at = NOW(),
				error_message = 'worker lease expired; attempt interrupted by recovery',
				duration_ms = NULL
			WHERE delivery_id = $1
			  AND completed_at IS NULL
		`, d.id)
		if err != nil {
			return 0, fmt.Errorf("mark interrupted attempt: %w", err)
		}

		// Determine new delivery state based on attempt budget
		var newStatus string
		var nextAttemptAt any
		var completedAt any

		if d.attemptCount >= maxAttempts {
			newStatus = "failed"
			completedAt = "NOW()"
			nextAttemptAt = nil
		} else {
			newStatus = "retry_scheduled"
			nextAttemptAt = "NOW()"
			completedAt = nil
		}

		// Update the delivery using PostgreSQL NOW() for consistency
		query := `
			UPDATE deliveries
			SET
				status = $2,
				next_attempt_at = ` + formatValue(nextAttemptAt) + `,
				completed_at = ` + formatValue(completedAt) + `,
				lease_token = NULL,
				lease_expires_at = NULL,
				updated_at = NOW()
			WHERE id = $1
			  AND status = 'processing'
			  AND lease_expires_at <= NOW()
		`
		tag, err := tx.Exec(ctx, query, d.id, newStatus)
		if err != nil {
			return 0, fmt.Errorf("update delivery: %w", err)
		}

		if tag.RowsAffected() != 1 {
			return 0, fmt.Errorf("delivery update affected %d rows, expected 1; delivery %s may have been modified concurrently", tag.RowsAffected(), d.id)
		}

		recoveredCount++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit recovery: %w", err)
	}

	return recoveredCount, nil
}

// formatValue returns the SQL literal for a value that may be nil or a string literal.
func formatValue(v any) string {
	if v == nil {
		return "NULL"
	}
	return v.(string)
}

func (r *PostgresRepository) ListByTenantID(
	ctx context.Context,
	tenantID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	return r.listDeliveries(ctx, "tenant_id = $1", []interface{}{tenantID}, filters)
}

func (r *PostgresRepository) ListByEventID(
	ctx context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	return r.listDeliveries(ctx, "tenant_id = $1 AND event_id = $2", []interface{}{tenantID, eventID}, filters)
}

func (r *PostgresRepository) ListByEndpointID(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	return r.listDeliveries(ctx, "tenant_id = $1 AND endpoint_id = $2", []interface{}{tenantID, endpointID}, filters)
}

func (r *PostgresRepository) listDeliveries(
	ctx context.Context,
	whereClause string,
	args []interface{},
	filters ListFilters,
) ([]Delivery, error) {
	if filters.Limit <= 0 {
		filters.Limit = 20
	}
	if filters.Limit > 100 {
		filters.Limit = 100
	}

	query := `
		SELECT
			id,
			tenant_id,
			event_id,
			endpoint_id,
			status,
			attempt_count,
			next_attempt_at,
			lease_token,
			lease_expires_at,
			completed_at,
			replay_of_delivery_id,
			created_at,
			updated_at
		FROM deliveries
		WHERE ` + whereClause

	argIndex := len(args) + 1

	if filters.Status != nil {
		query += fmt.Sprintf(" AND status = $%d", argIndex)
		args = append(args, *filters.Status)
		argIndex++
	}

	if filters.CursorCreatedAt != nil && filters.CursorID != nil {
		query += fmt.Sprintf(" AND (created_at < $%d OR (created_at = $%d AND id < $%d))", argIndex, argIndex+1, argIndex+2)
		args = append(args, *filters.CursorCreatedAt, *filters.CursorID, *filters.CursorID)
		argIndex += 3
	}

	query += " ORDER BY created_at DESC, id DESC"
	query += fmt.Sprintf(" LIMIT $%d", argIndex)
	args = append(args, filters.Limit)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	defer rows.Close()

	deliveries := make([]Delivery, 0)

	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, fmt.Errorf("scan delivery: %w", err)
		}
		deliveries = append(deliveries, *d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deliveries: %w", err)
	}

	return deliveries, nil
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db database.Querier, txStarter database.TxStarter) *PostgresRepository {
	return &PostgresRepository{
		db:        db,
		txStarter: txStarter,
	}
}

func scanDelivery(row pgx.Row) (*Delivery, error) {
	var d Delivery

	err := row.Scan(
		&d.ID,
		&d.TenantID,
		&d.EventID,
		&d.EndpointID,
		&d.Status,
		&d.AttemptCount,
		&d.NextAttemptAt,
		&d.LeaseToken,
		&d.LeaseExpiresAt,
		&d.CompletedAt,
		&d.ReplayOfDeliveryID,
		&d.CreatedAt,
		&d.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &d, nil
}
