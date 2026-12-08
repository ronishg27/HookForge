package apikey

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

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db database.Querier) *PostgresRepository {
	return &PostgresRepository{
		db: db,
	}
}

// Create implements [Repository].
func (p *PostgresRepository) Create(ctx context.Context, key *APIKey) error {

	query := `
	 	INSERT INTO api_keys (
				id, 
				tenant_id,
				name, 
				key_prefix,
				key_hash,
				permissions
			)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at
	`

	err := p.db.QueryRow(
		ctx,
		query,
		key.ID,
		key.TenantID,
		key.Name,
		key.KeyPrefix,
		key.KeyHash,
		permissionsToStrings(key.Permissions),
	).Scan(&key.CreatedAt)

	if err != nil {
		return fmt.Errorf("create API key: %w", err)
	}
	return nil
}

// GetByHash implements [Repository].
func (p *PostgresRepository) GetByHash(ctx context.Context, hash string) (*APIKey, error) {

	query :=
		`
		SELECT id, tenant_id, name, key_prefix, key_hash, permissions, created_at, last_used_at, revoked_at
		FROM api_keys
		WHERE key_hash = $1
	`

	key := &APIKey{}
	var permissionValues []string
	err := p.db.QueryRow(ctx, query, hash).Scan(
		&key.ID,
		&key.TenantID,
		&key.Name,
		&key.KeyPrefix,
		&key.KeyHash,
		&permissionValues,
		&key.CreatedAt,
		&key.LastUsedAt,
		&key.RevokedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get API key by hash: %w", err)
	}

	key.Permissions, err = permissionsFromStrings(permissionValues)
	if err != nil {
		return nil, fmt.Errorf("get API key by hash: %w", err)
	}
	return key, nil

}

// ListByTenantID implements [Repository].
func (p *PostgresRepository) ListByTenantID(ctx context.Context, tenantID uuid.UUID) ([]APIKey, error) {
	query := `
		SELECT
			id,
			tenant_id,
			name,
			key_prefix,
			key_hash,
			permissions,
			created_at,
			last_used_at,
			revoked_at
		FROM api_keys
		WHERE tenant_id = $1
		ORDER BY created_at DESC, id DESC
	`

	rows, err := p.db.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list API keys by tenant ID: %w", err)
	}

	defer rows.Close()

	keys := make([]APIKey, 0)

	for rows.Next() {
		var key APIKey
		var permissionValues []string
		if err := rows.Scan(
			&key.ID,
			&key.TenantID,
			&key.Name,
			&key.KeyPrefix,
			&key.KeyHash,
			&permissionValues,
			&key.CreatedAt,
			&key.LastUsedAt,
			&key.RevokedAt,
		); err != nil {
			return nil, fmt.Errorf("scan API key: %w", err)
		}

		key.Permissions, err = permissionsFromStrings(permissionValues)
		if err != nil {
			return nil, fmt.Errorf("get API key by hash: %w", err)
		}

		keys = append(keys, key)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate API keys: %w", err)
	}

	return keys, nil

}

// Revoke implements [Repository].
func (p *PostgresRepository) Revoke(ctx context.Context, tenantID uuid.UUID, keyID uuid.UUID) error {
	query := `
		UPDATE api_keys
		SET revoked_at = COALESCE(revoked_at, NOW())
		WHERE tenant_id = $1 AND id = $2
	`

	result, err := p.db.Exec(ctx, query, tenantID, keyID)
	if err != nil {
		return fmt.Errorf("revoke API key: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// UpdateLastUsed implements [Repository].
func (p *PostgresRepository) UpdateLastUsed(ctx context.Context, keyID uuid.UUID) error {
	query := `
		UPDATE api_keys
		SET last_used_at = NOW()
		WHERE id = $1
	`

	result, err := p.db.Exec(ctx, query, keyID)
	if err != nil {
		return fmt.Errorf("update last used at: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil

}
