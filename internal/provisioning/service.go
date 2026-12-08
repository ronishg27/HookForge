package provisioning

import (
	"context"
	"fmt"

	"github.com/ronishg27/HookForge/internal/apikey"
	"github.com/ronishg27/HookForge/internal/tenant"
)

type Service struct {
	db      TransactionBeginner
	factory RepositoryFactory
}

type Result struct {
	Tenant tenant.Tenant
	APIKey apikey.APIKey
	RawKey string
}

func NewService(db TransactionBeginner, factory RepositoryFactory) *Service {
	return &Service{
		db:      db,
		factory: factory,
	}
}

func (s *Service) Provision(
	ctx context.Context,
	tenantName string,
	keyName string,
	permissions []apikey.Permission,
) (*Result, error) {
	// Implementation for provisioning tenant with API key

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin provisioning transaction: %w", err)
	}

	defer tx.Rollback(ctx)

	tenantRepo := s.factory.NewTenantRepository(tx)
	tenantService := tenant.NewService(tenantRepo)

	newTenant, err := tenantService.Create(ctx, tenantName)
	if err != nil {
		return nil, fmt.Errorf("create tenant: %w", err)
	}

	apiKeyRepo := s.factory.NewAPIKeyRepository(tx)
	apiKeyService := apikey.NewService(apiKeyRepo)

	issuedKey, err := apiKeyService.CreateInitialKey(ctx, newTenant.ID, keyName, permissions)
	if err != nil {
		return nil, fmt.Errorf("create initial API key: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit provisioning transaction: %w", err)
	}

	return &Result{
		Tenant: *newTenant,
		APIKey: issuedKey.APIKey,
		RawKey: issuedKey.RawKey,
	}, nil
}
