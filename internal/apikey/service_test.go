package apikey

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeRepository struct {
	createErr    error
	created      *APIKey
	getByHashErr error
	foundKey     *APIKey

	listedKeys      []APIKey
	listErr         error
	listedTenantID  uuid.UUID
	revokeErr       error
	revokedTenantID uuid.UUID
	revokedKeyID    uuid.UUID
}

func (f *fakeRepository) Create(_ context.Context, key *APIKey) error {
	if f.createErr != nil {
		return f.createErr
	}

	copied := *key
	f.created = &copied
	key.CreatedAt = key.CreatedAt.UTC()
	return nil
}

func (f *fakeRepository) GetByHash(
	_ context.Context,
	hash string,
) (*APIKey, error) {
	if f.getByHashErr != nil {
		return nil, f.getByHashErr
	}

	if f.foundKey == nil {
		return nil, ErrNotFound
	}

	if f.foundKey.KeyHash != hash {
		return nil, ErrNotFound
	}

	return f.foundKey, nil
}

func (f *fakeRepository) ListByTenantID(
	_ context.Context,
	tenantID uuid.UUID,
) ([]APIKey, error) {
	f.listedTenantID = tenantID
	return f.listedKeys, f.listErr
}

func (f *fakeRepository) Revoke(
	_ context.Context,
	tenantID uuid.UUID,
	keyID uuid.UUID,
) error {
	f.revokedTenantID = tenantID
	f.revokedKeyID = keyID
	return f.revokeErr
}

func (f *fakeRepository) UpdateLastUsed(
	_ context.Context,
	_ uuid.UUID,
) error {
	return nil
}

func TestService_CreateKey_Success(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	tenantID := uuid.New()

	issued, err := service.CreateKey(context.Background(), tenantID, "  Development Key  ", nil, nil)
	if err != nil {
		t.Fatalf("CreateKey() error = %v", err)
	}

	if issued == nil {
		t.Fatal("CreateKey() returned nil")
	}

	if issued.RawKey == "" {
		t.Fatal("expected a raw API key")
	}

	if issued.APIKey.Name != "Development Key" {
		t.Errorf("expected trimmed name, got %q", issued.APIKey.Name)
	}

	if issued.APIKey.TenantID != tenantID {
		t.Errorf("unexpected tenant ID")
	}

	if issued.APIKey.KeyHash != hashKey(issued.RawKey) {
		t.Error("stored hash does not match raw key")
	}

	if issued.APIKey.KeyPrefix != extractKeyPrefix(issued.RawKey) {
		t.Error("stored prefix does not match raw key")
	}

	if repo.created == nil {
		t.Fatal("expected repository Create() to be called")
	}

	if repo.created.KeyHash != issued.APIKey.KeyHash {
		t.Error("persisted key hash does not match returned model")
	}
}

func TestService_CreateKey_EmptyTenantID(t *testing.T) {
	service := NewService(&fakeRepository{})

	_, err := service.CreateKey(context.Background(), uuid.Nil, "Development Key", nil, nil)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_CreateKey_EmptyName(t *testing.T) {
	service := NewService(&fakeRepository{})

	_, err := service.CreateKey(context.Background(), uuid.New(), "   ", nil, nil)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_CreateKey_NameTooLong(t *testing.T) {
	service := NewService(&fakeRepository{})

	name := make([]byte, 101)
	for i := range name {
		name[i] = 'a'
	}

	_, err := service.CreateKey(context.Background(), uuid.New(), string(name), nil, nil)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_CreateKey_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")
	repo := &fakeRepository{createErr: expectedErr}
	service := NewService(repo)

	_, err := service.CreateKey(context.Background(), uuid.New(), "Development Key", nil, nil)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestService_Validate_Success(t *testing.T) {
	rawKey, err := generateRawKey()
	if err != nil {
		t.Fatalf("generateRawKey() error = %v", err)
	}

	expectedAPIKey := &APIKey{
		ID:       uuid.New(),
		TenantID: uuid.New(),
		Name:     "Development Key",
		KeyHash:  hashKey(rawKey),
	}

	repo := &fakeRepository{
		foundKey: expectedAPIKey,
	}

	service := NewService(repo)

	actualKey, err := service.Validate(context.Background(), rawKey)

	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if actualKey == nil {
		t.Fatal("Validate() returned nil API key")
	}

	if actualKey.ID != expectedAPIKey.ID {
		t.Errorf("expected ID %v, got %v", expectedAPIKey.ID, actualKey.ID)
	}

	if actualKey.TenantID != expectedAPIKey.TenantID {
		t.Errorf(
			"expected tenant ID %v, got %v",
			expectedAPIKey.TenantID,
			actualKey.TenantID,
		)
	}
}

func TestService_Validate_InvalidFormat(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	_, err := service.Validate(
		context.Background(),
		"invalid-api-key",
	)

	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}

func TestService_Validate_NotFound(t *testing.T) {
	rawKey, err := generateRawKey()
	if err != nil {
		t.Fatalf("generateRawKey() error = %v", err)
	}

	service := NewService(&fakeRepository{})

	_, err = service.Validate(context.Background(), rawKey)

	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}

func TestService_Validate_Revoked(t *testing.T) {
	rawKey, err := generateRawKey()
	if err != nil {
		t.Fatalf("generateRawKey() error = %v", err)
	}

	revokedAt := time.Now()

	repo := &fakeRepository{
		foundKey: &APIKey{
			ID:        uuid.New(),
			TenantID:  uuid.New(),
			Name:      "Revoked Key",
			KeyHash:   hashKey(rawKey),
			RevokedAt: &revokedAt,
		},
	}

	service := NewService(repo)

	_, err = service.Validate(context.Background(), rawKey)

	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}

func TestService_Validate_RepositoryError(t *testing.T) {
	rawKey, err := generateRawKey()
	if err != nil {
		t.Fatalf("generateRawKey() error = %v", err)
	}

	expectedErr := errors.New("database unavailable")

	repo := &fakeRepository{
		getByHashErr: expectedErr,
	}

	service := NewService(repo)

	_, err = service.Validate(context.Background(), rawKey)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestService_List_Success(t *testing.T) {
	tenantID := uuid.New()

	expectedKeys := []APIKey{
		{ID: uuid.New(), TenantID: tenantID, Name: "Key One"},
		{ID: uuid.New(), TenantID: tenantID, Name: "Key Two"},
	}

	repo := &fakeRepository{
		listedKeys: expectedKeys,
	}

	service := NewService(repo)

	keys, err := service.List(context.Background(), tenantID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(keys) != len(expectedKeys) {
		t.Fatalf("expected %d keys, got %d", len(expectedKeys), len(keys))
	}

	if repo.listedTenantID != tenantID {
		t.Errorf("expected tenant ID %v, got %v", tenantID, repo.listedTenantID)
	}

	if keys[0].ID != expectedKeys[0].ID {
		t.Error("unexpected first API key")
	}
}

func TestService_Revoke_Success(t *testing.T) {
	tenantID := uuid.New()
	keyID := uuid.New()

	repo := &fakeRepository{}
	service := NewService(repo)

	err := service.Revoke(context.Background(), tenantID, keyID)
	if err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}

	if repo.revokedTenantID != tenantID {
		t.Error("unexpected tenant ID passed to repository")
	}

	if repo.revokedKeyID != keyID {
		t.Error("unexpected key ID passed to repository")
	}
}

func TestService_CreateKey_PermissionDelegationSuccess(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	actorPermissions := []Permission{
		PermissionEventsWrite,
		PermissionAPIKeysRead,
	}

	requestedPermissions := []Permission{
		PermissionEventsWrite,
	}

	issued, err := service.CreateKey(
		context.Background(),
		uuid.New(),
		"Delegated Key",
		requestedPermissions,
		actorPermissions,
	)
	if err != nil {
		t.Fatalf("CreateKey() error = %v", err)
	}

	if issued == nil {
		t.Fatal("CreateKey() returned nil")
	}

	if len(issued.APIKey.Permissions) != 1 ||
		issued.APIKey.Permissions[0] != PermissionEventsWrite {
		t.Errorf("unexpected permissions: %v", issued.APIKey.Permissions)
	}
}

func TestService_CreateKey_RejectsUnauthorizedPermission(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	_, err := service.CreateKey(
		context.Background(),
		uuid.New(),
		"Unauthorized Key",
		[]Permission{PermissionAPIKeysWrite},
		[]Permission{PermissionEventsWrite},
	)

	if !errors.Is(err, ErrInvalidPermissions) {
		t.Errorf("expected ErrInvalidPermissions, got %v", err)
	}

	if repo.created != nil {
		t.Error("expected repository Create() not to be called")
	}
}

func TestService_CreateKey_RejectsGrantWithoutActorPermissions(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	_, err := service.CreateKey(
		context.Background(),
		uuid.New(),
		"Unauthorized Key",
		[]Permission{PermissionEventsWrite},
		nil,
	)

	if !errors.Is(err, ErrInvalidPermissions) {
		t.Errorf("expected ErrInvalidPermissions, got %v", err)
	}

	if repo.created != nil {
		t.Error("expected repository Create() not to be called")
	}
}
