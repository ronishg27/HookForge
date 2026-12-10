package delivery

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/endpoint"
)

type EndpointLookup interface {
	GetByID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) (*endpoint.WebhookEndpoint, error)
}

type Service struct {
	repo         Repository
	endpointRepo EndpointLookup
}

func NewService(repo Repository, endpointRepo EndpointLookup) *Service {
	return &Service{
		repo:         repo,
		endpointRepo: endpointRepo,
	}
}

func (s *Service) GetByID(
	ctx context.Context,
	tenantID uuid.UUID,
	deliveryID uuid.UUID,
) (*Delivery, error) {
	if tenantID == uuid.Nil || deliveryID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	return s.repo.GetByID(ctx, tenantID, deliveryID)
}

func (s *Service) ListByTenantID(
	ctx context.Context,
	tenantID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	if tenantID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	return s.repo.ListByTenantID(ctx, tenantID, filters)
}

func (s *Service) ListByEventID(
	ctx context.Context,
	tenantID uuid.UUID,
	eventID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	if tenantID == uuid.Nil || eventID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	return s.repo.ListByEventID(ctx, tenantID, eventID, filters)
}

func (s *Service) ListByEndpointID(
	ctx context.Context,
	tenantID uuid.UUID,
	endpointID uuid.UUID,
	filters ListFilters,
) ([]Delivery, error) {
	if tenantID == uuid.Nil || endpointID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	return s.repo.ListByEndpointID(ctx, tenantID, endpointID, filters)
}

func (s *Service) ListAttempts(
	ctx context.Context,
	tenantID uuid.UUID,
	deliveryID uuid.UUID,
) ([]DeliveryAttempt, error) {
	if tenantID == uuid.Nil || deliveryID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	return s.repo.ListAttempts(ctx, tenantID, deliveryID)
}

type ReplayDeliveryInput struct {
	TenantID   uuid.UUID
	DeliveryID uuid.UUID
}

func (s *Service) ReplayDelivery(
	ctx context.Context,
	input ReplayDeliveryInput,
) (*Delivery, error) {
	if input.TenantID == uuid.Nil || input.DeliveryID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	original, err := s.repo.GetByID(ctx, input.TenantID, input.DeliveryID)
	if err != nil {
		return nil, err
	}
	if original == nil {
		return nil, ErrNotFound
	}

	if original.Status != StatusFailed {
		return nil, ErrInvalidTransition
	}

	if original.EndpointID == uuid.Nil {
		return nil, ErrInvalidTransition
	}

	endpoint, err := s.endpointRepo.GetByID(ctx, input.TenantID, original.EndpointID)
	if err != nil {
		return nil, err
	}
	if endpoint == nil {
		return nil, ErrNotFound
	}

	if !endpoint.IsActive {
		return nil, ErrInvalidTransition
	}

	newDelivery := &Delivery{
		ID:                 uuid.New(),
		TenantID:           input.TenantID,
		EventID:            original.EventID,
		EndpointID:         original.EndpointID,
		Status:             StatusPending,
		AttemptCount:       0,
		NextAttemptAt:      ptrTime(time.Now().UTC()),
		ReplayOfDeliveryID: &input.DeliveryID,
	}

	if err := s.repo.Create(ctx, newDelivery); err != nil {
		return nil, err
	}

	return newDelivery, nil
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
