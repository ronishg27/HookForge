package delivery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/endpoint"
)

type fakeDeliveryRepository struct {
	deliveries map[uuid.UUID]*Delivery

	getByIDErr        error
	listErr           error
	listByEventErr    error
	listByEndpointErr error
	createErr         error
	listAttemptsErr   error

	getByIDInput struct{ tenantID, deliveryID uuid.UUID }
	listInput    struct {
		tenantID uuid.UUID
		filters  ListFilters
	}
	listByEventInput struct {
		tenantID, eventID uuid.UUID
		filters           ListFilters
	}
	listByEndpointInput struct {
		tenantID, endpointID uuid.UUID
		filters              ListFilters
	}
	createInput       *Delivery
	listAttemptsInput struct{ tenantID, deliveryID uuid.UUID }
}

var _ Repository = (*fakeDeliveryRepository)(nil)

func newFakeDeliveryRepository() *fakeDeliveryRepository {
	return &fakeDeliveryRepository{
		deliveries: make(map[uuid.UUID]*Delivery),
	}
}

func (f *fakeDeliveryRepository) Create(ctx context.Context, d *Delivery) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.createInput = d
	f.deliveries[d.ID] = d
	return nil
}

func (f *fakeDeliveryRepository) GetByID(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) (*Delivery, error) {
	f.getByIDInput = struct{ tenantID, deliveryID uuid.UUID }{tenantID, deliveryID}
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	d, ok := f.deliveries[deliveryID]
	if !ok || d.TenantID != tenantID {
		return nil, ErrNotFound
	}
	return d, nil
}

func (f *fakeDeliveryRepository) ListByTenantID(ctx context.Context, tenantID uuid.UUID, filters ListFilters) ([]Delivery, error) {
	f.listInput = struct {
		tenantID uuid.UUID
		filters  ListFilters
	}{tenantID, filters}
	if f.listErr != nil {
		return nil, f.listErr
	}
	var deliveries []Delivery
	for _, d := range f.deliveries {
		if d.TenantID == tenantID {
			deliveries = append(deliveries, *d)
		}
	}
	return deliveries, nil
}

func (f *fakeDeliveryRepository) ListByEventID(ctx context.Context, tenantID uuid.UUID, eventID uuid.UUID, filters ListFilters) ([]Delivery, error) {
	f.listByEventInput = struct {
		tenantID, eventID uuid.UUID
		filters           ListFilters
	}{tenantID, eventID, filters}
	if f.listByEventErr != nil {
		return nil, f.listByEventErr
	}
	var deliveries []Delivery
	for _, d := range f.deliveries {
		if d.TenantID == tenantID && d.EventID == eventID {
			deliveries = append(deliveries, *d)
		}
	}
	return deliveries, nil
}

func (f *fakeDeliveryRepository) ListByEndpointID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, filters ListFilters) ([]Delivery, error) {
	f.listByEndpointInput = struct {
		tenantID, endpointID uuid.UUID
		filters              ListFilters
	}{tenantID, endpointID, filters}
	if f.listByEndpointErr != nil {
		return nil, f.listByEndpointErr
	}
	var deliveries []Delivery
	for _, d := range f.deliveries {
		if d.TenantID == tenantID && d.EndpointID == endpointID {
			deliveries = append(deliveries, *d)
		}
	}
	return deliveries, nil
}

func (f *fakeDeliveryRepository) ListAttempts(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) ([]DeliveryAttempt, error) {
	f.listAttemptsInput = struct{ tenantID, deliveryID uuid.UUID }{tenantID, deliveryID}
	if f.listAttemptsErr != nil {
		return nil, f.listAttemptsErr
	}
	return []DeliveryAttempt{}, nil
}

// ClaimReady, RenewLease, MarkDelivered, ScheduleRetry, MarkFailed, StartAttempt, CompleteAttempt, RecoverExpiredLeases not needed for service tests

func (f *fakeDeliveryRepository) ClaimReady(ctx context.Context, limit int, leaseDuration time.Duration) ([]Delivery, error) {
	return nil, nil
}
func (f *fakeDeliveryRepository) RenewLease(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, leaseDuration time.Duration) error {
	return nil
}
func (f *fakeDeliveryRepository) MarkDelivered(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, completedAt time.Time) error {
	return nil
}
func (f *fakeDeliveryRepository) ScheduleRetry(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, nextAttemptAt time.Time) error {
	return nil
}
func (f *fakeDeliveryRepository) MarkFailed(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID, completedAt time.Time) error {
	return nil
}
func (f *fakeDeliveryRepository) StartAttempt(ctx context.Context, deliveryID uuid.UUID, leaseToken uuid.UUID) (*DeliveryAttempt, error) {
	return nil, nil
}
func (f *fakeDeliveryRepository) CompleteAttempt(ctx context.Context, attemptID uuid.UUID, result AttemptResult) error {
	return nil
}
func (f *fakeDeliveryRepository) RecoverExpiredLeases(ctx context.Context, limit int, maxAttempts int) (int, error) {
	return 0, nil
}

type fakeEndpointLookup struct {
	endpoint *endpoint.WebhookEndpoint
	err      error
}

func (f *fakeEndpointLookup) GetByID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) (*endpoint.WebhookEndpoint, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.endpoint != nil && f.endpoint.TenantID != tenantID {
		return nil, endpoint.ErrNotFound
	}
	return f.endpoint, nil
}

func newTestService() (*Service, *fakeDeliveryRepository, *fakeEndpointLookup) {
	repo := newFakeDeliveryRepository()
	lookup := &fakeEndpointLookup{endpoint: &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: uuid.New(), IsActive: true}}
	s := NewService(repo, lookup)
	return s, repo, lookup
}

func TestService_GetByID(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	d := &Delivery{ID: uuid.New(), TenantID: tenantID}
	repo.deliveries[d.ID] = d

	got, err := s.GetByID(context.Background(), tenantID, d.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.ID != d.ID {
		t.Errorf("wrong delivery")
	}
	if repo.getByIDInput.tenantID != tenantID || repo.getByIDInput.deliveryID != d.ID {
		t.Errorf("repo not called with correct args")
	}
}

func TestService_GetByID_InvalidIDs(t *testing.T) {
	s, _, _ := newTestService()
	_, err := s.GetByID(context.Background(), uuid.Nil, uuid.New())
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
	_, err = s.GetByID(context.Background(), uuid.New(), uuid.Nil)
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_GetByID_NotFound(t *testing.T) {
	s, _, _ := newTestService()
	_, err := s.GetByID(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestService_ListByTenantID(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID}
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID}

	deliveries, err := s.ListByTenantID(context.Background(), tenantID, ListFilters{})
	if err != nil {
		t.Fatalf("ListByTenantID: %v", err)
	}
	if len(deliveries) != 2 {
		t.Errorf("expected 2 deliveries, got %d", len(deliveries))
	}
	if repo.listInput.tenantID != tenantID {
		t.Errorf("repo not called with correct tenantID")
	}
}

func TestService_ListByTenantID_InvalidTenant(t *testing.T) {
	s, _, _ := newTestService()
	_, err := s.ListByTenantID(context.Background(), uuid.Nil, ListFilters{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_ListByEventID(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	eventID := uuid.New()
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EventID: eventID}
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EventID: eventID}
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EventID: uuid.New()} // different event

	deliveries, err := s.ListByEventID(context.Background(), tenantID, eventID, ListFilters{})
	if err != nil {
		t.Fatalf("ListByEventID: %v", err)
	}
	if len(deliveries) != 2 {
		t.Errorf("expected 2 deliveries, got %d", len(deliveries))
	}
}

func TestService_ListByEndpointID(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	endpointID := uuid.New()
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID}
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID}
	repo.deliveries[uuid.New()] = &Delivery{ID: uuid.New(), TenantID: tenantID, EndpointID: uuid.New()} // different endpoint

	deliveries, err := s.ListByEndpointID(context.Background(), tenantID, endpointID, ListFilters{})
	if err != nil {
		t.Fatalf("ListByEndpointID: %v", err)
	}
	if len(deliveries) != 2 {
		t.Errorf("expected 2 deliveries, got %d", len(deliveries))
	}
}

func TestService_ListAttempts(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	deliveryID := uuid.New()

	attempts, err := s.ListAttempts(context.Background(), tenantID, deliveryID)
	if err != nil {
		t.Fatalf("ListAttempts: %v", err)
	}
	if attempts == nil {
		t.Fatal("expected non-nil attempts")
	}
	if repo.listAttemptsInput.tenantID != tenantID || repo.listAttemptsInput.deliveryID != deliveryID {
		t.Errorf("repo not called with correct args")
	}
}

func TestService_ReplayDelivery_Success(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()
	endpointID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: endpointID, TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: endpointID,
		Status:     StatusFailed,
	}

	replayed, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if err != nil {
		t.Fatalf("ReplayDelivery: %v", err)
	}

	if replayed == nil {
		t.Fatal("expected replayed delivery")
	}
	if replayed.TenantID != tenantID {
		t.Errorf("wrong tenantID")
	}
	if replayed.EventID != repo.deliveries[originalID].EventID {
		t.Errorf("wrong eventID")
	}
	if replayed.EndpointID != endpointID {
		t.Errorf("wrong endpointID")
	}
	if replayed.ReplayOfDeliveryID == nil || *replayed.ReplayOfDeliveryID != originalID {
		t.Errorf("ReplayOfDeliveryID not set correctly")
	}
	if replayed.Status != StatusPending {
		t.Errorf("expected pending status, got %s", replayed.Status)
	}
	if replayed.ID == originalID {
		t.Errorf("new delivery must have different ID")
	}

	if repo.createInput == nil {
		t.Fatal("repo.Create not called")
	}
	if repo.createInput.ID == originalID {
		t.Errorf("new delivery passed to repo has wrong ID")
	}
}

func TestService_ReplayDelivery_PendingRejected(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:       originalID,
		TenantID: tenantID,
		Status:   StatusPending,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expected ErrInvalidTransition, got %v", err)
	}
}

func TestService_ReplayDelivery_ProcessingRejected(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:       originalID,
		TenantID: tenantID,
		Status:   StatusProcessing,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expected ErrInvalidTransition, got %v", err)
	}
}

func TestService_ReplayDelivery_DeliveredRejected(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:       originalID,
		TenantID: tenantID,
		Status:   StatusDelivered,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expected ErrInvalidTransition, got %v", err)
	}
}

func TestService_ReplayDelivery_InactiveEndpointRejected(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()
	endpointID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: endpointID, TenantID: tenantID, IsActive: false}
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: endpointID,
		Status:     StatusFailed,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expected ErrInvalidTransition, got %v", err)
	}
}

func TestService_ReplayDelivery_OtherTenantNotFound(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:       originalID,
		TenantID: uuid.New(), // different tenant
		Status:   StatusFailed,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestService_ReplayDelivery_EndpointNotFound(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()
	endpointID := uuid.New()

	lookup.endpoint = nil
	lookup.err = endpoint.ErrNotFound
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: endpointID,
		Status:     StatusFailed,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, endpoint.ErrNotFound) {
		t.Errorf("expected endpoint.ErrNotFound, got %v", err)
	}
}

func TestService_ReplayDelivery_CreateFails(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: uuid.New(),
		Status:     StatusFailed,
	}
	repo.createErr = errors.New("database error")

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, repo.createErr) {
		t.Errorf("expected repo create error, got %v", err)
	}
}

func TestService_ReplayDelivery_InvalidInput(t *testing.T) {
	s, _, _ := newTestService()
	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: uuid.Nil, DeliveryID: uuid.New()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
	_, err = s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: uuid.New(), DeliveryID: uuid.Nil})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}
func TestService_ReplayDelivery_OriginalNil(t *testing.T) {
	s, repo, _ := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	repo.getByIDErr = nil
	// Not adding to repo.deliveries means GetByID will return ErrNotFound

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for nil original, got %v", err)
	}
}

func TestService_ReplayDelivery_EndpointNil(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = nil
	lookup.err = nil
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: uuid.New(),
		Status:     StatusFailed,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for nil endpoint, got %v", err)
	}
}

func TestService_ReplayDelivery_OriginalHasNilEndpointID(t *testing.T) {
	s, repo, lookup := newTestService()
	tenantID := uuid.New()
	originalID := uuid.New()

	lookup.endpoint = &endpoint.WebhookEndpoint{ID: uuid.New(), TenantID: tenantID, IsActive: true}
	repo.deliveries[originalID] = &Delivery{
		ID:         originalID,
		TenantID:   tenantID,
		EventID:    uuid.New(),
		EndpointID: uuid.Nil, // nil endpoint ID
		Status:     StatusFailed,
	}

	_, err := s.ReplayDelivery(context.Background(), ReplayDeliveryInput{TenantID: tenantID, DeliveryID: originalID})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expected ErrInvalidTransition for nil EndpointID, got %v", err)
	}
}
