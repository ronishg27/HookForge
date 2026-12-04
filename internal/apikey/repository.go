package apikey

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	Create(ctx context.Context, apiKey *APIKey) error
	GetByHash(ctx context.Context, hash string) (*APIKey, error)
	ListByTenantID(ctx context.Context, tenantID uuid.UUID) ([]APIKey, error)
	Revoke(ctx context.Context, tenantID, keyID uuid.UUID) error
	UpdateLastUsed(ctx context.Context, keyID uuid.UUID) error
}
