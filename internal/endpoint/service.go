package endpoint

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

type CreateEndpointInput struct {
	TenantID    uuid.UUID
	URL         string
	Description string
}

type UpdateEndpointInput struct {
	TenantID    uuid.UUID
	EndpointID  uuid.UUID
	URL         *string
	Description *string
}

type CreateEndpointResult struct {
	Endpoint      *WebhookEndpoint
	SigningSecret string
}

type SigningSecretManager interface {
	GenerateSecret() (string, error)

	Encrypt(
		plaintext string,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
	) ([]byte, error)

	Decrypt(
		ciphertext []byte,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
	) (string, error)
}

type Service struct {
	repo          Repository
	secretManager SigningSecretManager
}

func NewService(repo Repository, secretManager SigningSecretManager) *Service {
	return &Service{
		repo:          repo,
		secretManager: secretManager,
	}
}

func (s *Service) CreateEndpoint(
	ctx context.Context,
	input CreateEndpointInput,
) (*CreateEndpointResult, error) {
	if input.TenantID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	if s.secretManager == nil {
		return nil, ErrSecretManagerUnavailable
	}

	url := strings.TrimSpace(input.URL)
	description := strings.TrimSpace(input.Description)

	if err := validateEndpointURL(url); err != nil {
		return nil, err
	}

	if len([]rune(description)) > 255 {
		return nil, ErrInvalidInput
	}

	endpointID := uuid.New()

	// Generate a new plaintext signing secret.
	signingSecret, err := s.secretManager.GenerateSecret()
	if err != nil {
		return nil, fmt.Errorf("generate endpoint signing secret: %w", err)
	}

	// Encrypt it using the tenant and endpoint identifiers
	encryptedSecret, err := s.secretManager.Encrypt(
		signingSecret,
		input.TenantID,
		endpointID,
	)
	if err != nil {
		return nil, fmt.Errorf("encrypt endpoint signing secret: %w", err)
	}
	endpoint := &WebhookEndpoint{
		ID:                     endpointID,
		TenantID:               input.TenantID,
		URL:                    url,
		Description:            description,
		SigningSecretEncrypted: encryptedSecret,
		IsActive:               true,
	}

	if err := s.repo.Create(ctx, endpoint); err != nil {
		return nil, fmt.Errorf("create endpoint: %w", err)

	}

	return &CreateEndpointResult{
		Endpoint:      endpoint,
		SigningSecret: signingSecret,
	}, nil

}

func (s *Service) GetByID(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) (*WebhookEndpoint, error) {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	endpoint, err := s.repo.GetByID(ctx, tenantID, endpointID)
	if err != nil {
		return nil, fmt.Errorf("get endpoint: %w", err)
	}

	return endpoint, nil
}

func (s *Service) List(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]WebhookEndpoint, error) {
	if tenantID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	endpoints, err := s.repo.ListByTenantID(ctx, tenantID)

	if err != nil {
		return nil, fmt.Errorf("list endpoints: %w", err)
	}

	return endpoints, nil
}

func (s *Service) UpdateEndpoint(
	ctx context.Context,
	input UpdateEndpointInput,
) (*WebhookEndpoint, error) {
	if input.TenantID == uuid.Nil || input.EndpointID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	if input.URL == nil && input.Description == nil {
		return nil, ErrInvalidInput
	}

	endpoint, err := s.repo.GetByID(
		ctx, input.TenantID, input.EndpointID,
	)

	if err != nil {
		return nil, fmt.Errorf("get endpoint for update: %w", err)
	}

	if input.URL != nil {
		url := strings.TrimSpace(*input.URL)

		if err := validateEndpointURL(url); err != nil {
			return nil, err
		}

		endpoint.URL = url

	}

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)

		if len([]rune(description)) > 255 {
			return nil, ErrInvalidInput
		}

		endpoint.Description = description
	}

	if err := s.repo.Update(ctx, endpoint); err != nil {
		return nil, fmt.Errorf("update endpoint: %w", err)
	}

	return endpoint, nil
}

func (s *Service) DeactivateEndpoint(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) error {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return ErrInvalidInput
	}

	if err := s.repo.Deactivate(ctx, tenantID, endpointID); err != nil {
		return fmt.Errorf("deactivate endpoint: %w", err)
	}

	return nil
}

func validateEndpointURL(rawURL string) error {
	if rawURL == "" {
		return ErrInvalidInput
	}

	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return ErrInvalidInput
	}

	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ErrInvalidInput
	}

	if parsed.Host == "" || parsed.Hostname() == "" {
		return ErrInvalidInput
	}

	if parsed.User != nil {
		return ErrInvalidInput
	}

	if parsed.Fragment != "" {
		return ErrInvalidInput
	}

	if port := parsed.Port(); port != "" {
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return ErrInvalidInput
		}
	}

	hostname := strings.TrimSuffix(
		strings.ToLower(parsed.Hostname()),
		".",
	)

	if hostname == "" {
		return ErrInvalidInput
	}

	if ip := net.ParseIP(hostname); ip != nil {
		if !ip.IsGlobalUnicast() {
			return ErrInvalidInput
		}
	} else {
		if strings.Contains(hostname, ":") {
			return ErrInvalidInput
		}

		if hostname == "localhost" ||
			strings.HasSuffix(hostname, ".localhost") {
			return ErrInvalidInput
		}
	}

	return nil
}

func (s *Service) GetSigningSecret(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
) (string, error) {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return "", ErrInvalidInput
	}

	if s.secretManager == nil {
		return "", ErrSecretManagerUnavailable
	}

	endpoint, err := s.repo.GetByID(ctx, tenantID, endpointID)
	if err != nil {
		return "", fmt.Errorf("get endpoint signing secret: %w", err)
	}

	if len(endpoint.SigningSecretEncrypted) == 0 {
		return "", fmt.Errorf("endpoint signing secret is unavailable")
	}

	signingSecret, err := s.secretManager.Decrypt(
		endpoint.SigningSecretEncrypted,
		tenantID,
		endpointID,
	)
	if err != nil {
		return "", fmt.Errorf("decrypt endpoint signing secret: %w", err)
	}

	return signingSecret, nil
}
