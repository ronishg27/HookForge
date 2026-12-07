package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/ingestion"
)

type fakeEventIngestionService struct {
	result *ingestion.IngestEventResult
	err    error
	input  *ingestion.IngestEventInput
}

func (f *fakeEventIngestionService) IngestEvent(
	_ context.Context,
	input *ingestion.IngestEventInput,
) (*ingestion.IngestEventResult, error) {
	f.input = input
	return f.result, f.err
}

func TestEventHandler_IngestEvent_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	eventID := uuid.New()
	createdAt := time.Now().UTC()

	service := &fakeEventIngestionService{
		result: &ingestion.IngestEventResult{
			EventID:           eventID,
			EventType:         "order.created",
			Status:            "accepted",
			DeliveriesCreated: 2,
			CreatedAt:         createdAt,
		},
	}

	router := gin.New()
	router.POST("/events", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewEventHandler(service).IngestEvent(c)
	})

	body := `{"event_type":"order.created","payload":{"order_id":"123"}}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "order-123")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body: %s",
			recorder.Code, http.StatusAccepted, recorder.Body.String())
	}

	if service.input == nil {
		t.Fatal("expected ingestion service to be called")
	}

	if service.input.TenantID != tenantID {
		t.Errorf("tenant ID = %v, want %v", service.input.TenantID, tenantID)
	}

	if service.input.EventType != "order.created" {
		t.Errorf("event type = %q, want order.created", service.input.EventType)
	}

	if service.input.IdempotencyKey != "order-123" {
		t.Errorf("idempotency key = %q, want order-123", service.input.IdempotencyKey)
	}
}

func TestEventHandler_IngestEvent_Unauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeEventIngestionService{}
	handler := NewEventHandler(service)

	router := gin.New()
	router.POST("/events", handler.IngestEvent)

	req := httptest.NewRequest(http.MethodPost, "/events",
		strings.NewReader(`{"event_type":"order.created","payload":{}}`))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if service.input != nil {
		t.Fatal("ingestion service should not be called")
	}
}

func TestEventHandler_IngestEvent_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeEventIngestionService{}
	tenantID := uuid.New()

	router := gin.New()
	router.POST("/events", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewEventHandler(service).IngestEvent(c)
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/events",
		strings.NewReader(`{"event_type":`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if service.input != nil {
		t.Fatal("ingestion service should not be called")
	}
}

func TestEventHandler_IngestEvent_InvalidInput(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeEventIngestionService{
		err: ingestion.ErrInvalidInput,
	}

	router := gin.New()
	router.POST("/events", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: uuid.New(),
		})
		NewEventHandler(service).IngestEvent(c)
	})

	body := `{"event_type":"","payload":{}}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if service.input == nil {
		t.Fatal("expected ingestion service to be called")
	}
}

func TestEventHandler_IngestEvent_IdempotencyConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeEventIngestionService{
		err: ingestion.ErrIdempotencyConflict,
	}

	router := gin.New()
	router.POST("/events", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: uuid.New(),
		})
		NewEventHandler(service).IngestEvent(c)
	})

	body := `{"event_type":"order.created","payload":{}}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}

	if service.input == nil {
		t.Fatal("expected ingestion service to be called")
	}
}

func TestEventHandler_IngestEvent_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeEventIngestionService{
		err: errors.New("database connection failed"),
	}

	router := gin.New()
	router.POST("/events", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: uuid.New(),
		})
		NewEventHandler(service).IngestEvent(c)
	})

	body := `{"event_type":"order.created","payload":{}}`
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	if strings.Contains(recorder.Body.String(), "database connection failed") {
		t.Fatal("internal error details should not be exposed to the client")
	}
}
