package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/endpoint"
)

type fakeSubscriptionService struct {
	addResult       *endpoint.EndpointSubscription
	addErr          error
	listResult      []endpoint.EndpointSubscription
	listErr         error
	replaceErr      error
	removeErr       error
	addInput        endpoint.AddSubscriptionInput
	listTenantID    uuid.UUID
	listEndpointID  uuid.UUID
	replaceInput    endpoint.ReplaceSubscriptionsInput
	removeTenantID  uuid.UUID
	removeEndpoint  uuid.UUID
	removeEventType string
}

func (f *fakeSubscriptionService) Add(_ context.Context, input endpoint.AddSubscriptionInput) (*endpoint.EndpointSubscription, error) {
	f.addInput = input
	return f.addResult, f.addErr
}
func (f *fakeSubscriptionService) List(_ context.Context, tenantID uuid.UUID, endpointID uuid.UUID) ([]endpoint.EndpointSubscription, error) {
	f.listTenantID = tenantID
	f.listEndpointID = endpointID
	return f.listResult, f.listErr
}
func (f *fakeSubscriptionService) ReplaceAll(_ context.Context, input endpoint.ReplaceSubscriptionsInput) error {
	f.replaceInput = input
	return f.replaceErr
}
func (f *fakeSubscriptionService) Remove(_ context.Context, tenantID uuid.UUID, endpointID uuid.UUID, eventType string) error {
	f.removeTenantID = tenantID
	f.removeEndpoint = endpointID
	f.removeEventType = eventType
	return f.removeErr
}

func TestSubscriptionHandler_Add_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()
	service := &fakeSubscriptionService{addResult: &endpoint.EndpointSubscription{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID, EventType: "user.created", CreatedAt: now}}
	router := gin.New()
	router.POST("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewSubscriptionHandler(service).Add(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/endpoints/"+endpointID.String()+"/subscriptions", strings.NewReader(`{"event_type":"user.created"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if service.addInput.TenantID != tenantID || service.addInput.EndpointID != endpointID || service.addInput.EventType != "user.created" {
		t.Fatalf("unexpected input: %+v", service.addInput)
	}
}

func TestSubscriptionHandler_Add_Conflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeSubscriptionService{addErr: endpoint.ErrSubscriptionExists}
	router := gin.New()
	router.POST("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewSubscriptionHandler(service).Add(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/endpoints/"+uuid.NewString()+"/subscriptions", strings.NewReader(`{"event_type":"user.created"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusConflict, rec.Body.String())
	}
}

func TestSubscriptionHandler_List_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeSubscriptionService{listResult: []endpoint.EndpointSubscription{{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID, EventType: "user.created", CreatedAt: time.Now().UTC()}}}
	router := gin.New()
	router.GET("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewSubscriptionHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/endpoints/"+endpointID.String()+"/subscriptions", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if service.listTenantID != tenantID || service.listEndpointID != endpointID {
		t.Fatalf("unexpected list args: tenant=%v endpoint=%v", service.listTenantID, service.listEndpointID)
	}
}

func TestSubscriptionHandler_ReplaceAll_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeSubscriptionService{}
	router := gin.New()
	router.PUT("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewSubscriptionHandler(service).ReplaceAll(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/endpoints/"+endpointID.String()+"/subscriptions", strings.NewReader(`{"event_types":["user.created","user.updated"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if len(service.replaceInput.EventTypes) != 2 || service.replaceInput.EventTypes[0] != "user.created" {
		t.Fatalf("unexpected replace input: %+v", service.replaceInput)
	}
}

func TestSubscriptionHandler_ReplaceAll_EmptyList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeSubscriptionService{}
	router := gin.New()
	router.PUT("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewSubscriptionHandler(service).ReplaceAll(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/endpoints/"+endpointID.String()+"/subscriptions", strings.NewReader(`{"event_types":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if service.replaceInput.EventTypes == nil || len(service.replaceInput.EventTypes) != 0 {
		t.Fatalf("expected empty slice, got: %#v", service.replaceInput.EventTypes)
	}
}

func TestSubscriptionHandler_Remove_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeSubscriptionService{}
	router := gin.New()
	router.DELETE("/endpoints/:id/subscriptions/:eventType", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewSubscriptionHandler(service).Remove(c)
	})
	req := httptest.NewRequest(http.MethodDelete, "/endpoints/"+endpointID.String()+"/subscriptions/user.created", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if service.removeTenantID != tenantID || service.removeEndpoint != endpointID || service.removeEventType != "user.created" {
		t.Fatalf("unexpected remove args: tenant=%v endpoint=%v event=%q", service.removeTenantID, service.removeEndpoint, service.removeEventType)
	}
}

func TestSubscriptionHandler_Remove_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeSubscriptionService{removeErr: endpoint.ErrSubscriptionNotFound}
	router := gin.New()
	router.DELETE("/endpoints/:id/subscriptions/:eventType", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewSubscriptionHandler(service).Remove(c)
	})
	req := httptest.NewRequest(http.MethodDelete, "/endpoints/"+uuid.NewString()+"/subscriptions/user.created", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}
func TestSubscriptionHandler_ReplaceAll_MissingEventTypes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeSubscriptionService{}
	router := gin.New()
	router.PUT("/endpoints/:id/subscriptions", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewSubscriptionHandler(service).ReplaceAll(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/endpoints/"+uuid.NewString()+"/subscriptions", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if service.replaceInput.TenantID != uuid.Nil {
		t.Fatal("service should not be called when event_types is missing")
	}
}
