package provisioning

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/ronishg27/HookForge/internal/apikey"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/tenant"
)

type fakeTransaction struct {
	database.Querier
	commitErr   error
	rollbackErr error
	committed   bool
	rolledBack  bool
}

func (f *fakeTransaction) Commit(context.Context) error {
	f.committed = true
	return f.commitErr
}

func (f *fakeTransaction) Rollback(context.Context) error {
	f.rolledBack = true
	return f.rollbackErr
}

var _ Transaction = (*fakeTransaction)(nil)

type fakeTransactionBeginner struct {
	tx  Transaction
	err error
}

func (f *fakeTransactionBeginner) Begin(
	context.Context,
) (Transaction, error) {
	return f.tx, f.err
}

var _ TransactionBeginner = (*fakeTransactionBeginner)(nil)

type fakeRepositoryFactory struct {
	tenantRepo *fakeTenantRepository
	apiKeyRepo *fakeAPIKeyRepository
	tenantDB   database.Querier
	apiKeyDB   database.Querier
}

func (f *fakeRepositoryFactory) NewTenantRepository(db database.Querier) tenant.Repository {
	f.tenantDB = db
	return f.tenantRepo
}

func (f *fakeRepositoryFactory) NewAPIKeyRepository(db database.Querier) apikey.Repository {
	f.apiKeyDB = db
	return f.apiKeyRepo
}

var _ RepositoryFactory = (*fakeRepositoryFactory)(nil)

type fakeTenantRepository struct {
	created   *tenant.Tenant
	createErr error
}

func (f *fakeTenantRepository) Create(
	_ context.Context,
	newTenant *tenant.Tenant,
) error {
	if f.createErr != nil {
		return f.createErr
	}

	copied := *newTenant
	f.created = &copied
	return nil
}

func (f *fakeTenantRepository) GetByID(
	context.Context,
	uuid.UUID,
) (*tenant.Tenant, error) {
	return f.created, nil
}

type fakeAPIKeyRepository struct {
	created   *apikey.APIKey
	createErr error
}

func (f *fakeAPIKeyRepository) Create(
	_ context.Context,
	key *apikey.APIKey,
) error {
	if f.createErr != nil {
		return f.createErr
	}

	copied := *key
	f.created = &copied
	return nil
}

func (f *fakeAPIKeyRepository) GetByHash(
	context.Context,
	string,
) (*apikey.APIKey, error) {
	return nil, apikey.ErrNotFound
}

func (f *fakeAPIKeyRepository) ListByTenantID(
	context.Context,
	uuid.UUID,
) ([]apikey.APIKey, error) {
	return nil, nil
}

func (f *fakeAPIKeyRepository) Revoke(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) error {
	return nil
}

func (f *fakeAPIKeyRepository) UpdateLastUsed(
	context.Context,
	uuid.UUID,
) error {
	return nil
}

var (
	_ tenant.Repository = (*fakeTenantRepository)(nil)
	_ apikey.Repository = (*fakeAPIKeyRepository)(nil)
)

func TestService_Provision_Success(t *testing.T) {
	tx := &fakeTransaction{}
	beginner := &fakeTransactionBeginner{tx: tx}

	tenantRepo := &fakeTenantRepository{}
	apiKeyRepo := &fakeAPIKeyRepository{}

	factory := &fakeRepositoryFactory{
		tenantRepo: tenantRepo,
		apiKeyRepo: apiKeyRepo,
	}

	service := NewService(beginner, factory)

	result, err := service.Provision(
		context.Background(),
		"  HookForge  ",
		"  Initial Key  ",
		[]apikey.Permission{
			apikey.PermissionEventsWrite,
			apikey.PermissionAPIKeysRead,
			apikey.PermissionAPIKeysWrite,
		},
	)
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}

	if result == nil {
		t.Fatal("Provision() returned nil")
	}

	if result.Tenant.Name != "HookForge" {
		t.Errorf("tenant name = %q, want HookForge", result.Tenant.Name)
	}

	if result.APIKey.Name != "Initial Key" {
		t.Errorf("API key name = %q, want Initial Key", result.APIKey.Name)
	}

	if result.APIKey.TenantID != result.Tenant.ID {
		t.Error("API key tenant ID does not match created tenant")
	}

	if result.RawKey == "" {
		t.Error("expected raw API key")
	}

	if !tx.committed {
		t.Error("expected transaction to commit")
	}

	if tenantRepo.created.ID != result.Tenant.ID {
		t.Error("tenant was not persisted")
	}

	if apiKeyRepo.created.ID != result.APIKey.ID {
		t.Error("API key was not persisted")
	}

	if factory.tenantDB != tx {
		t.Error("tenant repository did not receive the transaction")
	}

	if factory.apiKeyDB != tx {
		t.Error("API key repository did not receive the transaction")
	}
}

func TestService_Provision_BeginFailure(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	beginner := &fakeTransactionBeginner{
		err: expectedErr,
	}

	service := NewService(beginner, &fakeRepositoryFactory{})

	result, err := service.Provision(
		context.Background(),
		"HookForge",
		"Initial Key",
		[]apikey.Permission{
			apikey.PermissionEventsWrite,
			apikey.PermissionAPIKeysRead,
			apikey.PermissionAPIKeysWrite,
		},
	)

	if result != nil {
		t.Error("expected nil result")
	}

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}
}

func TestService_Provision_TenantCreationFailure(t *testing.T) {
	expectedErr := errors.New("tenant creation failed")

	tx := &fakeTransaction{}
	beginner := &fakeTransactionBeginner{tx: tx}

	tenantRepo := &fakeTenantRepository{
		createErr: expectedErr,
	}
	apiKeyRepo := &fakeAPIKeyRepository{}

	factory := &fakeRepositoryFactory{
		tenantRepo: tenantRepo,
		apiKeyRepo: apiKeyRepo,
	}

	service := NewService(beginner, factory)

	result, err := service.Provision(
		context.Background(),
		"HookForge",
		"Initial Key",
		[]apikey.Permission{
			apikey.PermissionEventsWrite,
			apikey.PermissionAPIKeysRead,
			apikey.PermissionAPIKeysWrite,
		},
	)

	if result != nil {
		t.Error("expected nil result")
	}

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}

	if tx.committed {
		t.Error("transaction should not commit")
	}

	if !tx.rolledBack {
		t.Error("expected transaction rollback")
	}

	if apiKeyRepo.created != nil {
		t.Error("API key should not be created when tenant creation fails")
	}
}

func TestService_Provision_APIKeyCreationFailure(t *testing.T) {
	expectedErr := errors.New("API key creation failed")

	tx := &fakeTransaction{}
	beginner := &fakeTransactionBeginner{tx: tx}

	tenantRepo := &fakeTenantRepository{}
	apiKeyRepo := &fakeAPIKeyRepository{
		createErr: expectedErr,
	}

	factory := &fakeRepositoryFactory{
		tenantRepo: tenantRepo,
		apiKeyRepo: apiKeyRepo,
	}

	service := NewService(beginner, factory)

	result, err := service.Provision(
		context.Background(),
		"HookForge",
		"Initial Key",
		[]apikey.Permission{
			apikey.PermissionEventsWrite,
			apikey.PermissionAPIKeysRead,
			apikey.PermissionAPIKeysWrite,
		},
	)

	if result != nil {
		t.Error("expected nil result")
	}

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}

	if tenantRepo.created == nil {
		t.Error("expected tenant creation to have been attempted")
	}

	if tx.committed {
		t.Error("transaction should not commit")
	}

	if !tx.rolledBack {
		t.Error("expected transaction rollback")
	}
}

func TestService_Provision_CommitFailure(t *testing.T) {
	expectedErr := errors.New("commit failed")

	tx := &fakeTransaction{
		commitErr: expectedErr,
	}

	beginner := &fakeTransactionBeginner{tx: tx}

	factory := &fakeRepositoryFactory{
		tenantRepo: &fakeTenantRepository{},
		apiKeyRepo: &fakeAPIKeyRepository{},
	}

	service := NewService(beginner, factory)

	result, err := service.Provision(
		context.Background(),
		"HookForge",
		"Initial Key",
		[]apikey.Permission{
			apikey.PermissionEventsWrite,
			apikey.PermissionAPIKeysRead,
			apikey.PermissionAPIKeysWrite,
		},
	)

	if result != nil {
		t.Error("expected nil result")
	}

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}

	if !tx.committed {
		t.Error("expected commit to be attempted")
	}

	if !tx.rolledBack {
		t.Error("expected deferred rollback to be attempted")
	}
}
