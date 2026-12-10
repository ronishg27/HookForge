package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type fakeDeliveryService struct {
	getByIDResult        *delivery.Delivery
	getByIDErr           error
	listResult           []delivery.Delivery
	listErr              error
	listByEventResult    []delivery.Delivery
	listByEventErr       error
	listByEndpointResult []delivery.Delivery
	listByEndpointErr    error
	listAttemptsResult   []delivery.DeliveryAttempt
	listAttemptsErr      error
	replayResult         *delivery.Delivery
	replayErr            error

	getByIDInput struct{ tenantID, deliveryID uuid.UUID }
	listInput    struct {
		tenantID uuid.UUID
		filters  delivery.ListFilters
	}
	listByEventInput struct {
		tenantID, eventID uuid.UUID
		filters           delivery.ListFilters
	}
	listByEndpointInput struct {
		tenantID, endpointID uuid.UUID
		filters              delivery.ListFilters
	}
	listAttemptsInput struct{ tenantID, deliveryID uuid.UUID }
	replayInput       delivery.ReplayDeliveryInput
}

func (f *fakeDeliveryService) GetByID(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) (*delivery.Delivery, error) {
	f.getByIDInput = struct{ tenantID, deliveryID uuid.UUID }{tenantID, deliveryID}
	return f.getByIDResult, f.getByIDErr
}
func (f *fakeDeliveryService) ListByTenantID(ctx context.Context, tenantID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error) {
	f.listInput = struct {
		tenantID uuid.UUID
		filters  delivery.ListFilters
	}{tenantID, filters}
	return f.listResult, f.listErr
}
func (f *fakeDeliveryService) ListByEventID(ctx context.Context, tenantID uuid.UUID, eventID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error) {
	f.listByEventInput = struct {
		tenantID, eventID uuid.UUID
		filters           delivery.ListFilters
	}{tenantID, eventID, filters}
	return f.listByEventResult, f.listByEventErr
}
func (f *fakeDeliveryService) ListByEndpointID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error) {
	f.listByEndpointInput = struct {
		tenantID, endpointID uuid.UUID
		filters              delivery.ListFilters
	}{tenantID, endpointID, filters}
	return f.listByEndpointResult, f.listByEndpointErr
}
func (f *fakeDeliveryService) ListAttempts(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) ([]delivery.DeliveryAttempt, error) {
	f.listAttemptsInput = struct{ tenantID, deliveryID uuid.UUID }{tenantID, deliveryID}
	return f.listAttemptsResult, f.listAttemptsErr
}
func (f *fakeDeliveryService) ReplayDelivery(ctx context.Context, input delivery.ReplayDeliveryInput) (*delivery.Delivery, error) {
	f.replayInput = input
	return f.replayResult, f.replayErr
}

func TestDeliveryHandler_List(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	now := time.Now().UTC()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.listInput.tenantID != tenantID {
		t.Errorf("tenantID mismatch")
	}
}

func TestDeliveryHandler_List_WithFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?limit=5&status=failed&cursor_created_at=2024-01-01T00:00:00Z&cursor_id=00000000-0000-0000-0000-000000000001", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.listInput.filters.Limit != 5 {
		t.Errorf("limit not parsed: %d", service.listInput.filters.Limit)
	}
	if service.listInput.filters.Status == nil || *service.listInput.filters.Status != delivery.StatusFailed {
		t.Errorf("status not parsed: %v", service.listInput.filters.Status)
	}
	if service.listInput.filters.CursorCreatedAt == nil || service.listInput.filters.CursorID == nil {
		t.Errorf("cursor not parsed")
	}
}

func TestDeliveryHandler_List_InvalidLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?limit=-1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_List_InvalidStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?status=invalid", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_List_InvalidCursorCreatedAt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?cursor_created_at=invalid", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_List_InvalidCursorID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?cursor_id=invalid", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_List_IncompleteCursor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	service := &fakeDeliveryService{listResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries?cursor_created_at=2024-01-01T00:00:00Z", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_Get(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	deliveryID := uuid.New()
	now := time.Now().UTC()
	service := &fakeDeliveryService{getByIDResult: &delivery.Delivery{ID: deliveryID, TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}}
	router := gin.New()
	router.GET("/deliveries/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+deliveryID.String(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.getByIDInput.tenantID != tenantID || service.getByIDInput.deliveryID != deliveryID {
		t.Errorf("args mismatch")
	}
}

func TestDeliveryHandler_Get_NilResult(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	deliveryID := uuid.New()
	service := &fakeDeliveryService{getByIDResult: nil, getByIDErr: nil}
	router := gin.New()
	router.GET("/deliveries/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+deliveryID.String(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_Get_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeDeliveryService{getByIDErr: delivery.ErrNotFound}
	router := gin.New()
	router.GET("/deliveries/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewDeliveryHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+uuid.NewString(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestDeliveryHandler_Get_NextAttemptAt_OmittedWhenNil(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	deliveryID := uuid.New()
	now := time.Now().UTC()
	// Delivery with nil NextAttemptAt (failed/delivered terminal state)
	service := &fakeDeliveryService{getByIDResult: &delivery.Delivery{
		ID:            deliveryID,
		TenantID:      tenantID,
		Status:        delivery.StatusDelivered,
		CreatedAt:     now,
		UpdatedAt:     now,
		NextAttemptAt: nil,
	}}
	router := gin.New()
	router.GET("/deliveries/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+deliveryID.String(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	// next_attempt_at should be omitted from JSON when nil
	if _, ok := resp["next_attempt_at"]; ok {
		t.Errorf("expected next_attempt_at to be omitted when nil, got %v", resp["next_attempt_at"])
	}
}

func TestDeliveryHandler_Get_NextAttemptAt_SerializedWhenPresent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	deliveryID := uuid.New()
	now := time.Now().UTC()
	nextAttempt := now.Add(time.Hour)
	// Delivery with non-nil NextAttemptAt (retry_scheduled/pending)
	service := &fakeDeliveryService{getByIDResult: &delivery.Delivery{
		ID:            deliveryID,
		TenantID:      tenantID,
		Status:        delivery.StatusRetryScheduled,
		CreatedAt:     now,
		UpdatedAt:     now,
		NextAttemptAt: &nextAttempt,
	}}
	router := gin.New()
	router.GET("/deliveries/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+deliveryID.String(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	// next_attempt_at should be present and correctly formatted
	nextAttemptAtVal, ok := resp["next_attempt_at"]
	if !ok {
		t.Fatal("expected next_attempt_at to be present when non-nil")
	}

	// Verify RFC3339 format (standard Go time.Time JSON marshaling)
	gotTime, err := time.Parse(time.RFC3339Nano, nextAttemptAtVal.(string))
	if err != nil {
		t.Fatalf("next_attempt_at not RFC3339 format: %v", err)
	}
	if !gotTime.Equal(nextAttempt) {
		t.Errorf("next_attempt_at mismatch: expected %v, got %v", nextAttempt, gotTime)
	}
}

func TestDeliveryHandler_ListByEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	eventID := uuid.New()
	service := &fakeDeliveryService{listByEventResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/events/:eventID/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).ListByEvent(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/events/"+eventID.String()+"/deliveries", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if service.listByEventInput.tenantID != tenantID || service.listByEventInput.eventID != eventID {
		t.Errorf("args mismatch")
	}
}

func TestDeliveryHandler_ListByEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeDeliveryService{listByEndpointResult: []delivery.Delivery{}}
	router := gin.New()
	router.GET("/endpoints/:id/deliveries", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).ListByEndpoint(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/endpoints/"+endpointID.String()+"/deliveries", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if service.listByEndpointInput.tenantID != tenantID || service.listByEndpointInput.endpointID != endpointID {
		t.Errorf("args mismatch")
	}
}

func TestDeliveryHandler_ListAttempts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	deliveryID := uuid.New()
	now := time.Now().UTC()
	service := &fakeDeliveryService{listAttemptsResult: []delivery.DeliveryAttempt{{ID: uuid.New(), DeliveryID: deliveryID, AttemptNumber: 1, StartedAt: now}}}
	router := gin.New()
	router.GET("/deliveries/:id/attempts", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).ListAttempts(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/deliveries/"+deliveryID.String()+"/attempts", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.listAttemptsInput.tenantID != tenantID || service.listAttemptsInput.deliveryID != deliveryID {
		t.Errorf("args mismatch")
	}
}

func TestDeliveryHandler_Replay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	originalID := uuid.New()
	newID := uuid.New()
	now := time.Now().UTC()
	service := &fakeDeliveryService{replayResult: &delivery.Delivery{ID: newID, TenantID: tenantID, EventID: uuid.New(), EndpointID: uuid.New(), Status: delivery.StatusPending, ReplayOfDeliveryID: &originalID, CreatedAt: now, UpdatedAt: now}}
	router := gin.New()
	router.POST("/deliveries/:id/replay", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Replay(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/deliveries/"+originalID.String()+"/replay", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.replayInput.TenantID != tenantID || service.replayInput.DeliveryID != originalID {
		t.Errorf("args mismatch")
	}
}

func TestDeliveryHandler_Replay_NilResult(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	originalID := uuid.New()
	service := &fakeDeliveryService{replayResult: nil, replayErr: nil}
	router := gin.New()
	router.POST("/deliveries/:id/replay", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewDeliveryHandler(service).Replay(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/deliveries/"+originalID.String()+"/replay", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryHandler_Replay_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeDeliveryService{replayErr: delivery.ErrNotFound}
	router := gin.New()
	router.POST("/deliveries/:id/replay", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewDeliveryHandler(service).Replay(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/deliveries/"+uuid.NewString()+"/replay", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestDeliveryHandler_Replay_InvalidTransition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeDeliveryService{replayErr: delivery.ErrInvalidTransition}
	router := gin.New()
	router.POST("/deliveries/:id/replay", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewDeliveryHandler(service).Replay(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/deliveries/"+uuid.NewString()+"/replay", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body=%s", rec.Code, rec.Body.String())
	}
}
