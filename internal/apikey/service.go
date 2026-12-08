package apikey

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

type IssuedKey struct {
	APIKey APIKey
	RawKey string
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateKey(
	ctx context.Context,
	tenantID uuid.UUID,
	name string,
	permissions []Permission,
	actorPermissions []Permission,
) (*IssuedKey, error) {

	if err := validateCreateKeyInput(tenantID, name); err != nil {
		return nil, err
	}

	if err := ValidatePermissions(actorPermissions); err != nil {
		return nil, err
	}

	if err := ValidatePermissions(permissions); err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)

	allowed := make(map[Permission]struct{}, len(actorPermissions))

	for _, p := range actorPermissions {
		allowed[p] = struct{}{}
	}

	for _, p := range permissions {
		if _, ok := allowed[p]; !ok {
			return nil, fmt.Errorf(
				"%w: cannot grant permission %q",
				ErrInvalidPermissions,
				p,
			)
		}
	}

	return s.createKey(ctx, tenantID, name, permissions)
}

func (s *Service) Validate(
	ctx context.Context,
	rawKey string,
) (*APIKey, error) {

	if !isValidKeyFormat(rawKey) {
		return nil, ErrInvalidKey
	}

	keyHash := hashKey(rawKey)

	apiKey, err := s.repo.GetByHash(ctx, keyHash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidKey
		}
		return nil, fmt.Errorf("retrieve API key: %w", err)
	}

	if apiKey == nil || apiKey.RevokedAt != nil {
		return nil, ErrInvalidKey
	}

	// update last used timestamp will be handled by the middleware.
	return apiKey, nil
}

func (s *Service) List(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]APIKey, error) {
	if tenantID == uuid.Nil {
		return nil, fmt.Errorf("%w: tenant ID is required", ErrInvalidInput)
	}

	keys, err := s.repo.ListByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list API keys: %w", err)
	}
	return keys, nil
}

func (s *Service) Revoke(
	ctx context.Context,
	tenantID uuid.UUID,
	keyID uuid.UUID,
) error {

	if tenantID == uuid.Nil {
		return fmt.Errorf("%w: tenant ID is required", ErrInvalidInput)
	}

	if keyID == uuid.Nil {
		return fmt.Errorf("%w: key ID is required", ErrInvalidInput)
	}

	if err := s.repo.Revoke(ctx, tenantID, keyID); err != nil {
		return fmt.Errorf("revoke API key: %w", err)
	}
	return nil
}

func (s *Service) UpdateLastUsed(
	ctx context.Context,
	keyID uuid.UUID,
) error {
	if keyID == uuid.Nil {
		return fmt.Errorf("%w: key ID is required", ErrInvalidInput)
	}

	if err := s.repo.UpdateLastUsed(ctx, keyID); err != nil {
		return fmt.Errorf("update API key last used : %w", err)
	}

	return nil
}

// CreateInitialKey creates an API key during trusted tenant provisioning.
// It must not be exposed through ordinary API routes.
func (s *Service) CreateInitialKey(
	ctx context.Context,
	tenantID uuid.UUID,
	name string,
	permissions []Permission,
) (*IssuedKey, error) {
	if err := validateCreateKeyInput(tenantID, name); err != nil {
		return nil, err
	}

	if err := ValidatePermissions(permissions); err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)
	return s.createKey(ctx, tenantID, name, permissions)
}

// ------ HELPER FUNCTIONS ------

func (s *Service) createKey(
	ctx context.Context,
	tenantID uuid.UUID,
	name string,
	permissions []Permission,
) (*IssuedKey, error) {

	rawKey, err := generateRawKey()
	if err != nil {
		return nil, fmt.Errorf("generate API key: %w", err)
	}

	key := &APIKey{
		ID:          uuid.New(),
		TenantID:    tenantID,
		Name:        name,
		KeyPrefix:   extractKeyPrefix(rawKey),
		KeyHash:     hashKey(rawKey),
		Permissions: append([]Permission(nil), permissions...),
	}

	if err := s.repo.Create(ctx, key); err != nil {
		return nil, fmt.Errorf("persist API key: %w", err)
	}

	return &IssuedKey{
		APIKey: *key,
		RawKey: rawKey,
	}, nil
}

func validateCreateKeyInput(tenantID uuid.UUID, name string) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("%w: tenant ID is required", ErrInvalidInput)
	}

	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: key name must be valid UTF-8", ErrInvalidInput)
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: key name is required", ErrInvalidInput)
	}

	if utf8.RuneCountInString(name) > 100 {
		return fmt.Errorf("%w: key name must not exceed 100 characters", ErrInvalidInput)
	}

	return nil
}
