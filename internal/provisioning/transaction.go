package provisioning

import (
	"context"

	"github.com/ronishg27/HookForge/internal/apikey"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/tenant"
)

type Transaction interface {
	database.Querier
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type TransactionBeginner interface {
	Begin(ctx context.Context) (Transaction, error)
}

type RepositoryFactory interface {
	NewTenantRepository(db database.Querier) tenant.Repository
	NewAPIKeyRepository(db database.Querier) apikey.Repository
}
