package tenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{
		pool: pool,
	}
}

func (r *PostgresRepository) Create(ctx context.Context, tenant *Tenant) error {

	query := `
	INSERT INTO tenants (id, name)
	VALUES ($1, $2)
	RETURNING created_at, updated_at
	`

	err := r.pool.QueryRow(
		ctx,
		query,
		tenant.ID,
		tenant.Name,
	).Scan(
		&tenant.CreatedAt,
		&tenant.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("create tenant: %w", err)
	}

	return nil
}

func (r *PostgresRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*Tenant, error) {

	query := `
		SELECT id, name, created_at, updated_at 
		FROM tenants
		WHERE id = $1
	`

	tenant := &Tenant{}

	err := r.pool.QueryRow(
		ctx,
		query,
		id,
	).Scan(
		&tenant.ID,
		&tenant.Name,
		&tenant.CreatedAt,
		&tenant.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get tenant by id: %w", err)
	}

	return tenant, nil
}
