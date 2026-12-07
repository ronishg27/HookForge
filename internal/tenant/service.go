package tenant

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) Create(
	ctx context.Context,
	name string,
) (*Tenant, error) {
	name = strings.TrimSpace(name)

	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	newTenant := &Tenant{
		ID:   uuid.New(),
		Name: name,
	}

	if err := s.repo.Create(ctx, newTenant); err != nil {
		return nil, err
	}

	return newTenant, nil
}
