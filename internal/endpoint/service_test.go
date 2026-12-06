package endpoint

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/secret"
)

type fakeSigningSecretManager struct {
	secret              string
	encrypted           []byte
	generateErr         error
	encryptErr          error
	generateCalls       int
	encryptCalls        int
	encryptedInput      string
	encryptedTenantID   uuid.UUID
	encryptedEndpointID uuid.UUID
	decryptErr          error
}

func (m *fakeSigningSecretManager) GenerateSecret() (string, error) {
	m.generateCalls++

	if m.generateErr != nil {
		return "", m.generateErr
	}

	if m.secret == "" {
		m.secret = "whsec_test-signing-secret"
	}

	return m.secret, nil
}

func (m *fakeSigningSecretManager) Encrypt(
	plaintext string,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) ([]byte, error) {

	m.encryptCalls++

	m.encryptedInput = plaintext
	m.encryptedTenantID = tenantID
	m.encryptedEndpointID = endpointID

	if m.encryptErr != nil {
		return nil, m.encryptErr
	}

	if m.encrypted == nil {
		m.encrypted = []byte("encrypted-test-secret")
	}

	return append([]byte(nil), m.encrypted...), nil
}

func newTestEndpointService(repo Repository) *Service {
	return NewService(repo, &fakeSigningSecretManager{})
}

func TestValidateEndpointURL(t *testing.T) {
	tests := []struct {
		name    string
		rawURL  string
		wantErr bool
	}{
		// Accepted URLs.
		{
			name:   "https with path is accepted",
			rawURL: "https://example.com/webhooks",
		},
		{
			name:   "http with path is accepted",
			rawURL: "http://example.com/webhooks",
		},
		{
			name:   "https without path is accepted",
			rawURL: "https://example.com",
		},
		{
			name:   "https with valid port is accepted",
			rawURL: "https://example.com:8443/webhooks",
		},
		{
			name:   "https with query string is accepted",
			rawURL: "https://example.com/webhooks?token=abc123",
		},
		{
			name:   "https with global IPv6 literal is accepted",
			rawURL: "https://[2606:4700:4700::1111]/webhook",
		},
		{
			// This is deliberately only the initial syntactic check. Private
			// ranges are blocked at delivery time, after DNS resolution.
			name:   "private IPv4 literal passes initial check",
			rawURL: "https://10.0.0.1/webhook",
		},

		// Rejected URLs.
		{
			name:    "empty URL is rejected",
			rawURL:  "",
			wantErr: true,
		},
		{
			name:    "unsupported scheme is rejected",
			rawURL:  "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "missing scheme is rejected",
			rawURL:  "example.com/webhooks",
			wantErr: true,
		},
		{
			name:    "missing host is rejected",
			rawURL:  "https://",
			wantErr: true,
		},
		{
			name:    "credentials are rejected",
			rawURL:  "https://user:pass@example.com",
			wantErr: true,
		},
		{
			name:    "out of range port is rejected",
			rawURL:  "https://example.com:99999",
			wantErr: true,
		},
		{
			name:    "zero port is rejected",
			rawURL:  "https://example.com:0",
			wantErr: true,
		},
		{
			name:    "non numeric port is rejected",
			rawURL:  "https://example.com:abc",
			wantErr: true,
		},
		{
			name:    "localhost is rejected",
			rawURL:  "https://localhost/webhook",
			wantErr: true,
		},
		{
			name:    "localhost subdomain is rejected",
			rawURL:  "https://api.localhost/webhook",
			wantErr: true,
		},
		{
			name:    "localhost with trailing dot is rejected",
			rawURL:  "https://localhost./webhook",
			wantErr: true,
		},
		{
			name:    "IPv4 loopback is rejected",
			rawURL:  "https://127.0.0.1/webhook",
			wantErr: true,
		},
		{
			name:    "IPv6 loopback is rejected",
			rawURL:  "https://[::1]/webhook",
			wantErr: true,
		},
		{
			name:    "unspecified IPv4 address is rejected",
			rawURL:  "https://0.0.0.0/webhook",
			wantErr: true,
		},
		{
			name:    "IPv4 link-local is rejected",
			rawURL:  "https://169.254.1.1/webhook",
			wantErr: true,
		},
		{
			name:    "IPv6 link-local is rejected",
			rawURL:  "https://[fe80::1]/webhook",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateEndpointURL(tt.rawURL)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf(
						"validateEndpointURL(%q) error = %v, want ErrInvalidInput",
						tt.rawURL,
						err,
					)
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"validateEndpointURL(%q) error = %v, want nil",
					tt.rawURL,
					err,
				)
			}
		})
	}
}

type fakeEndpointRepository struct {
	endpoints map[uuid.UUID]*WebhookEndpoint

	createErr     error
	getByIDErr    error
	listErr       error
	updateErr     error
	deactivateErr error
}

var _ Repository = (*fakeEndpointRepository)(nil)

func newFakeEndpointRepository() *fakeEndpointRepository {
	return &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}
}

func (f *fakeEndpointRepository) Create(
	ctx context.Context,
	endpoint *WebhookEndpoint,
) error {
	if f.createErr != nil {
		return f.createErr
	}

	f.endpoints[endpoint.ID] = endpoint
	return nil
}

func (f *fakeEndpointRepository) GetByID(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) (*WebhookEndpoint, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}

	endpoint, exists := f.endpoints[endpointID]
	if !exists || endpoint.TenantID != tenantID {
		return nil, ErrNotFound
	}

	return endpoint, nil
}

func (f *fakeEndpointRepository) ListByTenantID(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]WebhookEndpoint, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	var endpoints []WebhookEndpoint

	for _, endpoint := range f.endpoints {
		if endpoint.TenantID == tenantID {
			endpoints = append(endpoints, *endpoint)
		}
	}

	return endpoints, nil
}

func (f *fakeEndpointRepository) Update(
	ctx context.Context,
	endpoint *WebhookEndpoint,
) error {
	if f.updateErr != nil {
		return f.updateErr
	}

	f.endpoints[endpoint.ID] = endpoint
	return nil
}

func (f *fakeEndpointRepository) Deactivate(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) error {
	if f.deactivateErr != nil {
		return f.deactivateErr
	}

	endpoint, exists := f.endpoints[endpointID]
	if !exists || endpoint.TenantID != tenantID {
		return ErrNotFound
	}

	endpoint.IsActive = false
	return nil
}

func TestService_GetByID(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
		IsActive: true,
	}

	repo.endpoints[endpoint.ID] = endpoint

	actual, err := service.GetByID(
		context.Background(),
		tenantID,
		endpoint.ID,
	)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if actual.ID != endpoint.ID {
		t.Errorf("expected endpoint ID %s, got %s", endpoint.ID, actual.ID)
	}
}

func TestService_GetByID_InvalidTenantID(t *testing.T) {
	service := newTestEndpointService(newFakeEndpointRepository())

	_, err := service.GetByID(
		context.Background(),
		uuid.Nil,
		uuid.New(),
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_GetByID_InvalidEndpointID(t *testing.T) {
	service := newTestEndpointService(newFakeEndpointRepository())

	_, err := service.GetByID(
		context.Background(),
		uuid.New(),
		uuid.Nil,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_GetByID_NotFound(t *testing.T) {
	service := newTestEndpointService(newFakeEndpointRepository())

	_, err := service.GetByID(
		context.Background(),
		uuid.New(),
		uuid.New(),
	)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestService_List(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()

	for i := 0; i < 2; i++ {
		endpoint := &WebhookEndpoint{
			ID:       uuid.New(),
			TenantID: tenantID,
			URL:      "https://example.com/webhook",
			IsActive: true,
		}
		repo.endpoints[endpoint.ID] = endpoint
	}

	// An endpoint belonging to another tenant must not appear.
	otherEndpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: uuid.New(),
		URL:      "https://other.example.com/webhook",
		IsActive: true,
	}
	repo.endpoints[otherEndpoint.ID] = otherEndpoint

	actual, err := service.List(context.Background(), tenantID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(actual) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(actual))
	}
}

func TestService_List_InvalidTenantID(t *testing.T) {
	service := newTestEndpointService(newFakeEndpointRepository())

	_, err := service.List(context.Background(), uuid.Nil)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Update_URLOnly(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:          uuid.New(),
		TenantID:    tenantID,
		URL:         "https://old.example.com/webhook",
		Description: "Original description",
		IsActive:    true,
	}
	repo.endpoints[endpoint.ID] = endpoint

	newURL := "https://new.example.com/webhook"

	updated, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		URL:        &newURL,
	})
	if err != nil {
		t.Fatalf("UpdateEndpoint() error = %v", err)
	}

	if updated.URL != newURL {
		t.Errorf("URL = %q, want %q", updated.URL, newURL)
	}

	if updated.Description != "Original description" {
		t.Errorf("Description = %q, want original description", updated.Description)
	}
}

func TestService_Update_DescriptionOnly(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:          uuid.New(),
		TenantID:    tenantID,
		URL:         "https://example.com/webhook",
		Description: "Original description",
		IsActive:    true,
	}
	repo.endpoints[endpoint.ID] = endpoint

	newDescription := "Updated description"

	updated, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:    tenantID,
		EndpointID:  endpoint.ID,
		Description: &newDescription,
	})
	if err != nil {
		t.Fatalf("UpdateEndpoint() error = %v", err)
	}

	if updated.Description != newDescription {
		t.Errorf("Description = %q, want %q", updated.Description, newDescription)
	}

	if updated.URL != "https://example.com/webhook" {
		t.Errorf("URL changed unexpectedly: %q", updated.URL)
	}
}

func TestService_Update_BothFields(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:          uuid.New(),
		TenantID:    tenantID,
		URL:         "https://old.example.com/webhook",
		Description: "Old description",
		IsActive:    true,
	}
	repo.endpoints[endpoint.ID] = endpoint

	newURL := "https://new.example.com/webhook"
	newDescription := "New description"

	updated, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:    tenantID,
		EndpointID:  endpoint.ID,
		URL:         &newURL,
		Description: &newDescription,
	})
	if err != nil {
		t.Fatalf("UpdateEndpoint() error = %v", err)
	}

	if updated.URL != newURL {
		t.Errorf("URL = %q, want %q", updated.URL, newURL)
	}

	if updated.Description != newDescription {
		t.Errorf("Description = %q, want %q", updated.Description, newDescription)
	}
}

func TestService_Update_NoFields(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:   uuid.New(),
		EndpointID: uuid.New(),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("UpdateEndpoint() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestService_Update_InvalidURL(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
	}
	repo.endpoints[endpoint.ID] = endpoint

	invalidURL := "ftp://example.com/webhook"

	_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:   tenantID,
		EndpointID: endpoint.ID,
		URL:        &invalidURL,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("UpdateEndpoint() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestService_Update_DescriptionTooLong(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
	}
	repo.endpoints[endpoint.ID] = endpoint

	description := strings.Repeat("a", 256)

	_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:    tenantID,
		EndpointID:  endpoint.ID,
		Description: &description,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("UpdateEndpoint() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestService_Update_InvalidIDs(t *testing.T) {
	tests := []struct {
		name       string
		tenantID   uuid.UUID
		endpointID uuid.UUID
	}{
		{
			name:       "nil tenant ID",
			tenantID:   uuid.Nil,
			endpointID: uuid.New(),
		},
		{
			name:       "nil endpoint ID",
			tenantID:   uuid.New(),
			endpointID: uuid.Nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeEndpointRepository()
			service := newTestEndpointService(repo)

			description := "Updated description"

			_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
				TenantID:    tt.tenantID,
				EndpointID:  tt.endpointID,
				Description: &description,
			})

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("UpdateEndpoint() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}

func TestService_Update_NotFound(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:    uuid.New(),
		EndpointID:  uuid.New(),
		Description: stringPointer("Updated description"),
	})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateEndpoint() error = %v, want %v", err, ErrNotFound)
	}
}

func TestService_Update_RepositoryError(t *testing.T) {
	repo := newFakeEndpointRepository()
	repo.updateErr = errors.New("database unavailable")

	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
	}
	repo.endpoints[endpoint.ID] = endpoint

	description := "Updated description"

	_, err := service.UpdateEndpoint(context.Background(), UpdateEndpointInput{
		TenantID:    tenantID,
		EndpointID:  endpoint.ID,
		Description: &description,
	})

	if !errors.Is(err, repo.updateErr) {
		t.Errorf("UpdateEndpoint() error = %v, want repository error", err)
	}
}

func stringPointer(value string) *string {
	return &value
}

func TestService_DeactivateEndpoint_Success(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
		IsActive: true,
	}
	repo.endpoints[endpoint.ID] = endpoint

	err := service.DeactivateEndpoint(
		context.Background(),
		tenantID,
		endpoint.ID,
	)
	if err != nil {
		t.Fatalf("DeactivateEndpoint() error = %v", err)
	}

	if endpoint.IsActive {
		t.Error("expected endpoint to be inactive")
	}
}

func TestService_DeactivateEndpoint_InvalidTenantID(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	err := service.DeactivateEndpoint(
		context.Background(),
		uuid.Nil,
		uuid.New(),
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("DeactivateEndpoint() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestService_DeactivateEndpoint_InvalidEndpointID(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	err := service.DeactivateEndpoint(
		context.Background(),
		uuid.New(),
		uuid.Nil,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("DeactivateEndpoint() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestService_DeactivateEndpoint_NotFound(t *testing.T) {
	repo := newFakeEndpointRepository()
	service := newTestEndpointService(repo)

	err := service.DeactivateEndpoint(
		context.Background(),
		uuid.New(),
		uuid.New(),
	)

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("DeactivateEndpoint() error = %v, want %v", err, ErrNotFound)
	}
}

func TestService_DeactivateEndpoint_RepositoryError(t *testing.T) {
	repo := newFakeEndpointRepository()
	repo.deactivateErr = errors.New("database unavailable")

	service := newTestEndpointService(repo)

	tenantID := uuid.New()
	endpoint := &WebhookEndpoint{
		ID:       uuid.New(),
		TenantID: tenantID,
		URL:      "https://example.com/webhook",
		IsActive: true,
	}
	repo.endpoints[endpoint.ID] = endpoint

	err := service.DeactivateEndpoint(
		context.Background(),
		tenantID,
		endpoint.ID,
	)

	if !errors.Is(err, repo.deactivateErr) {
		t.Errorf("DeactivateEndpoint() error = %v, want repository error", err)
	}
}

func TestService_CreateEndpoint_GeneratesAndEncryptsSigningSecret(t *testing.T) {
	tenantID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	secretManager := &fakeSigningSecretManager{
		secret:    "whsec_test-signing-secret",
		encrypted: []byte("encrypted-test-secret"),
	}

	service := NewService(repo, secretManager)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID:    tenantID,
			URL:         "https://example.com/webhook",
			Description: "Test endpoint",
		},
	)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	if result == nil || result.Endpoint == nil {
		t.Fatal("expected endpoint creation result")
	}

	if result.SigningSecret != secretManager.secret {
		t.Error("returned signing secret does not match generated secret")
	}

	if secretManager.generateCalls != 1 {
		t.Errorf("expected 1 secret generation, got %d", secretManager.generateCalls)
	}

	if secretManager.encryptCalls != 1 {
		t.Errorf("expected 1 encryption call, got %d", secretManager.encryptCalls)
	}

	if secretManager.encryptedInput != secretManager.secret {
		t.Error("expected generated plaintext secret to be passed to encryption")
	}

	if secretManager.encryptedTenantID != tenantID {
		t.Error("incorrect tenant ID passed to encryption")
	}

	if secretManager.encryptedEndpointID != result.Endpoint.ID {
		t.Error("incorrect endpoint ID passed to encryption")
	}

	if !bytes.Equal(
		result.Endpoint.SigningSecretEncrypted,
		secretManager.encrypted,
	) {
		t.Error("endpoint does not contain the encrypted secret")
	}

	stored, exists := repo.endpoints[result.Endpoint.ID]
	if !exists {
		t.Fatal("expected endpoint to be persisted")
	}

	if !bytes.Equal(stored.SigningSecretEncrypted, secretManager.encrypted) {
		t.Error("persisted endpoint contains incorrect encrypted secret")
	}

	if len(repo.endpoints) != 1 {
		t.Errorf("expected 1 persisted endpoint, got %d", len(repo.endpoints))
	}
}

func TestService_CreateEndpoint_SecretGenerationFailure(t *testing.T) {
	generationErr := errors.New("secret generation failed")

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	secretManager := &fakeSigningSecretManager{
		generateErr: generationErr,
	}

	service := NewService(repo, secretManager)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID: uuid.New(),
			URL:      "https://example.com/webhook",
		},
	)

	if !errors.Is(err, generationErr) {
		t.Fatalf("expected generation error, got %v", err)
	}

	if result != nil {
		t.Error("expected nil result")
	}

	if len(repo.endpoints) != 0 {
		t.Error("endpoint should not be persisted")
	}

	if secretManager.encryptCalls != 0 {
		t.Error("encryption should not run after generation failure")
	}
}

func TestService_CreateEndpoint_EncryptionFailure(t *testing.T) {
	encryptionErr := errors.New("encryption failed")

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	secretManager := &fakeSigningSecretManager{
		secret:     "whsec_test-signing-secret",
		encryptErr: encryptionErr,
	}

	service := NewService(repo, secretManager)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID: uuid.New(),
			URL:      "https://example.com/webhook",
		},
	)

	if !errors.Is(err, encryptionErr) {
		t.Fatalf("expected encryption error, got %v", err)
	}

	if result != nil {
		t.Error("expected nil result")
	}

	if len(repo.endpoints) != 0 {
		t.Error("endpoint should not be persisted")
	}

	if secretManager.generateCalls != 1 {
		t.Errorf("expected 1 generation call, got %d", secretManager.generateCalls)
	}
}

func TestService_CreateEndpoint_RepositoryFailure(t *testing.T) {
	repositoryErr := errors.New("database insert failed")

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
		createErr: repositoryErr,
	}

	secretManager := &fakeSigningSecretManager{
		secret:    "whsec_test-signing-secret",
		encrypted: []byte("encrypted-test-secret"),
	}

	service := NewService(repo, secretManager)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID: uuid.New(),
			URL:      "https://example.com/webhook",
		},
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf("expected repository error, got %v", err)
	}

	if result != nil {
		t.Error("expected nil result when persistence fails")
	}

	if len(repo.endpoints) != 0 {
		t.Error("endpoint should not be persisted")
	}
}

func TestService_CreateEndpoint_RealSecretManager(t *testing.T) {
	tenantID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = 0x42
	}

	manager, err := secret.NewManager(masterKey)
	if err != nil {
		t.Fatalf("create secret manager: %v", err)
	}

	service := NewService(repo, manager)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID: tenantID,
			URL:      "https://example.com/webhook",
		},
	)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	if result.SigningSecret == "" {
		t.Fatal("expected plaintext signing secret")
	}

	if result.Endpoint.SigningSecretEncrypted == nil {
		t.Fatal("expected encrypted signing secret")
	}

	if string(result.Endpoint.SigningSecretEncrypted) == result.SigningSecret {
		t.Fatal("plaintext secret must not be stored as ciphertext")
	}

	decrypted, err := manager.Decrypt(
		result.Endpoint.SigningSecretEncrypted,
		tenantID,
		result.Endpoint.ID,
	)
	if err != nil {
		t.Fatalf("decrypt persisted secret: %v", err)
	}

	if decrypted != result.SigningSecret {
		t.Error("decrypted secret does not match returned signing secret")
	}

	stored := repo.endpoints[result.Endpoint.ID]
	if stored == nil {
		t.Fatal("endpoint was not persisted")
	}

	if stored.SigningSecretEncrypted == nil {
		t.Fatal("persisted endpoint has no encrypted signing secret")
	}
}

func TestService_CreateEndpoint_SecretManagerUnavailable(t *testing.T) {
	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	service := NewService(repo, nil)

	result, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID: uuid.New(),
			URL:      "https://example.com/webhook",
		},
	)

	if !errors.Is(err, ErrSecretManagerUnavailable) {
		t.Fatalf("expected ErrSecretManagerUnavailable, got %v", err)
	}

	if result != nil {
		t.Error("expected nil result")
	}

	if len(repo.endpoints) != 0 {
		t.Error("endpoint should not be persisted")
	}
}

func (m *fakeSigningSecretManager) Decrypt(
	ciphertext []byte,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) (string, error) {
	if m.decryptErr != nil {
		return "", m.decryptErr
	}

	return m.encryptedInput, nil
}

func TestService_GetSigningSecret(t *testing.T) {
	tenantID := uuid.New()
	endpointID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: map[uuid.UUID]*WebhookEndpoint{
			endpointID: {
				ID:                     endpointID,
				TenantID:               tenantID,
				SigningSecretEncrypted: []byte("encrypted-test-secret"),
			},
		},
	}

	secretManager := &fakeSigningSecretManager{
		encryptedInput: "whsec_test-signing-secret",
	}

	service := NewService(repo, secretManager)

	got, err := service.GetSigningSecret(
		context.Background(),
		tenantID,
		endpointID,
	)
	if err != nil {
		t.Fatalf("get signing secret: %v", err)
	}

	if got != secretManager.encryptedInput {
		t.Errorf("expected signing secret %q, got %q",
			secretManager.encryptedInput, got)
	}
}

func TestService_GetSigningSecret_WrongTenant(t *testing.T) {
	tenantID := uuid.New()
	endpointID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: map[uuid.UUID]*WebhookEndpoint{
			endpointID: {
				ID:       endpointID,
				TenantID: tenantID,
			},
		},
	}

	service := NewService(repo, &fakeSigningSecretManager{})

	_, err := service.GetSigningSecret(
		context.Background(),
		uuid.New(),
		endpointID,
	)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestService_GetSigningSecret_DecryptionFailure(t *testing.T) {
	tenantID := uuid.New()
	endpointID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: map[uuid.UUID]*WebhookEndpoint{
			endpointID: {
				ID:                     endpointID,
				TenantID:               tenantID,
				SigningSecretEncrypted: []byte("encrypted-test-secret"),
			},
		},
	}

	decryptionErr := errors.New("decryption failed")

	secretManager := &fakeSigningSecretManager{
		decryptErr: decryptionErr,
	}

	service := NewService(repo, secretManager)

	_, err := service.GetSigningSecret(
		context.Background(),
		tenantID,
		endpointID,
	)

	if !errors.Is(err, decryptionErr) {
		t.Fatalf("expected decryption error, got %v", err)
	}
}

func TestService_GetSigningSecret_EmptyEncryptedSecret(t *testing.T) {
	tenantID := uuid.New()
	endpointID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: map[uuid.UUID]*WebhookEndpoint{
			endpointID: {
				ID:       endpointID,
				TenantID: tenantID,
			},
		},
	}

	service := NewService(repo, &fakeSigningSecretManager{})

	_, err := service.GetSigningSecret(
		context.Background(),
		tenantID,
		endpointID,
	)

	if err == nil {
		t.Fatal("expected error for missing encrypted secret")
	}
}

func TestService_CreateAndRetrieveSigningSecret(t *testing.T) {
	tenantID := uuid.New()

	repo := &fakeEndpointRepository{
		endpoints: make(map[uuid.UUID]*WebhookEndpoint),
	}

	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = 0x42
	}

	manager, err := secret.NewManager(masterKey)
	if err != nil {
		t.Fatalf("create secret manager: %v", err)
	}

	service := NewService(repo, manager)

	// Create endpoint and generate its signing secret.
	created, err := service.CreateEndpoint(
		context.Background(),
		CreateEndpointInput{
			TenantID:    tenantID,
			URL:         "https://example.com/webhook",
			Description: "Secret lifecycle test",
		},
	)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	// Verify encrypted secret was persisted.
	stored := repo.endpoints[created.Endpoint.ID]
	if stored == nil {
		t.Fatal("endpoint was not persisted")
	}

	if len(stored.SigningSecretEncrypted) == 0 {
		t.Fatal("expected encrypted signing secret")
	}

	if string(stored.SigningSecretEncrypted) == created.SigningSecret {
		t.Fatal("plaintext signing secret must not be stored")
	}

	// Retrieve the plaintext secret through the service.
	retrieved, err := service.GetSigningSecret(
		context.Background(),
		tenantID,
		created.Endpoint.ID,
	)
	if err != nil {
		t.Fatalf("retrieve signing secret: %v", err)
	}

	if retrieved != created.SigningSecret {
		t.Error("retrieved signing secret does not match the original")
	}
}
