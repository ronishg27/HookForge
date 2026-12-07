package provisioning

import (
	"github.com/ronishg27/HookForge/internal/apikey"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/tenant"
)

type PostgresRepositoryFactory struct {
}

func (PostgresRepositoryFactory) NewTenantRepository(db database.Querier) tenant.Repository {
	return tenant.NewPostgresRepository(db)
}

func (PostgresRepositoryFactory) NewAPIKeyRepository(
	db database.Querier,
) apikey.Repository {
	return apikey.NewPostgresRepository(db)
}
