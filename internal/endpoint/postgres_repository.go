package endpoint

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

// Create implements [Repository].
func (p *PostgresRepository) Create(ctx context.Context, endpoint *WebhookEndpoint) error {
	query := `
		INSERT INTO webhook_endpoints (
			id,
			tenant_id,
			url,
			description,
			signing_secret_encrypted,
			is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at, updated_at
	`

	err := p.db.QueryRow(
		ctx,
		query,
		endpoint.ID,
		endpoint.TenantID,
		endpoint.URL,
		endpoint.Description,
		endpoint.SigningSecretEncrypted,
		endpoint.IsActive,
	).Scan(
		&endpoint.CreatedAt,
		&endpoint.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("create webhook endpoint: %w", err)
	}

	return nil
}

// Deactivate implements [Repository].
func (p *PostgresRepository) Deactivate(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) error {
	query := `
		UPDATE webhook_endpoints
		SET
			is_active = FALSE,
			updated_at = NOW()
		WHERE tenant_id = $1
		  AND id = $2
		  AND is_active = TRUE
	`

	tag, err := p.db.Exec(
		ctx, query, tenantID, endpointID,
	)

	if err != nil {
		return fmt.Errorf("deactivate webhook endpoint: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// GetByID implements [Repository].
func (p *PostgresRepository) GetByID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) (*WebhookEndpoint, error) {

	query := `
		SELECT
			id,
			tenant_id,
			url,
			description,
			signing_secret_encrypted,
			is_active,
			created_at,
			updated_at
		FROM webhook_endpoints
		WHERE tenant_id = $1
		  AND id = $2
	`

	endpoint := &WebhookEndpoint{}
	err := p.db.QueryRow(
		ctx,
		query, tenantID, endpointID,
	).Scan(
		&endpoint.ID,
		&endpoint.TenantID,
		&endpoint.URL,
		&endpoint.Description,
		&endpoint.SigningSecretEncrypted,
		&endpoint.IsActive,
		&endpoint.CreatedAt,
		&endpoint.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get webhook endpoint by id: %w", err)
	}

	return endpoint, nil
}

// ListByTenantID implements [Repository].
func (p *PostgresRepository) ListByTenantID(ctx context.Context, tenantID uuid.UUID) ([]WebhookEndpoint, error) {
	query := `
		SELECT
			id,
			tenant_id,
			url,
			description,
			signing_secret_encrypted,
			is_active,
			created_at,
			updated_at
		FROM webhook_endpoints
		WHERE tenant_id = $1
		ORDER BY created_at DESC, id DESC
`
	rows, err := p.db.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list webhook endpoints by tenant id: %w", err)
	}

	defer rows.Close()

	endpoints := make([]WebhookEndpoint, 0)

	for rows.Next() {
		var endpoint WebhookEndpoint

		err := rows.Scan(
			&endpoint.ID,
			&endpoint.TenantID,
			&endpoint.URL,
			&endpoint.Description,
			&endpoint.SigningSecretEncrypted,
			&endpoint.IsActive,
			&endpoint.CreatedAt,
			&endpoint.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan webhook endpoint: %w", err)
		}

		endpoints = append(endpoints, endpoint)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate webhook endpoints: %w", err)
	}

	return endpoints, nil

}

// Update implements [Repository].
func (p *PostgresRepository) Update(ctx context.Context, endpoint *WebhookEndpoint) error {
	query := `
		UPDATE webhook_endpoints
		SET
			url = $1,
			description = $2,
			updated_at = NOW()
		WHERE tenant_id = $3
		AND id = $4
		RETURNING updated_at
	`

	err := p.db.QueryRow(
		ctx, query,
		endpoint.URL,
		endpoint.Description,
		endpoint.TenantID,
		endpoint.ID,
	).Scan(
		&endpoint.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("update webhook endpoint: %w", err)
	}
	return nil
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{
		db: db,
	}
}
