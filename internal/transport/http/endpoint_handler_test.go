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

type fakeEndpointService struct {
	createResult *endpoint.CreateEndpointResult
	createErr    error
	endpoint     *endpoint.WebhookEndpoint
	list         []endpoint.WebhookEndpoint
	err          error

	createInput     endpoint.CreateEndpointInput
	updateInput     endpoint.UpdateEndpointInput
	getTenantID     uuid.UUID
	getEndpointID   uuid.UUID
	listTenantID    uuid.UUID
	deactivateTID   uuid.UUID
	deactivateEID   uuid.UUID
	deactivateCalls int
}

func (f *fakeEndpointService) CreateEndpoint(_ context.Context, input endpoint.CreateEndpointInput) (*endpoint.CreateEndpointResult, error) {
	f.createInput = input
	return f.createResult, f.createErr
}
func (f *fakeEndpointService) GetByID(_ context.Context, tenantID uuid.UUID, endpointID uuid.UUID) (*endpoint.WebhookEndpoint, error) {
	f.getTenantID = tenantID
	f.getEndpointID = endpointID
	return f.endpoint, f.err
}
func (f *fakeEndpointService) List(_ context.Context, tenantID uuid.UUID) ([]endpoint.WebhookEndpoint, error) {
	f.listTenantID = tenantID
	return f.list, f.err
}
func (f *fakeEndpointService) UpdateEndpoint(_ context.Context, input endpoint.UpdateEndpointInput) (*endpoint.WebhookEndpoint, error) {
	f.updateInput = input
	return f.endpoint, f.err
}
func (f *fakeEndpointService) DeactivateEndpoint(_ context.Context, tenantID uuid.UUID, endpointID uuid.UUID) error {
	f.deactivateCalls++
	f.deactivateTID = tenantID
	f.deactivateEID = endpointID
	return f.err
}

func TestEndpointHandler_Create_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()
	service := &fakeEndpointService{
		createResult: &endpoint.CreateEndpointResult{
			Endpoint:      &endpoint.WebhookEndpoint{ID: endpointID, TenantID: tenantID, URL: "https://example.com/hook", Description: "desc", IsActive: true, CreatedAt: now, UpdatedAt: now, SigningSecretEncrypted: []byte("encrypted")},
			SigningSecret: "whsec_test",
		},
	}
	router := gin.New()
	router.POST("/endpoints", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewEndpointHandler(service).Create(c)
	})

	req := httptest.NewRequest(http.MethodPost, "/endpoints", strings.NewReader(`{"url":"https://example.com/hook","description":"desc"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if service.createInput.TenantID != tenantID || service.createInput.URL != "https://example.com/hook" || service.createInput.Description != "desc" {
		t.Fatalf("unexpected input: %+v", service.createInput)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"signing_secret":"whsec_test"`) {
		t.Fatalf("expected signing secret in response: %s", body)
	}
	if strings.Contains(body, "signing_secret_encrypted") || strings.Contains(body, "encrypted") {
		t.Fatalf("encrypted secret leaked: %s", body)
	}
}

func TestEndpointHandler_Create_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{}
	router := gin.New()
	router.POST("/endpoints", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Create(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/endpoints", strings.NewReader(`{"url":`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusBadRequest)
	}
	if service.createInput.TenantID != uuid.Nil {
		t.Fatal("service should not be called")
	}
}

func TestEndpointHandler_Create_InvalidInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{createErr: endpoint.ErrInvalidInput}
	router := gin.New()
	router.POST("/endpoints", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Create(c)
	})
	req := httptest.NewRequest(http.MethodPost, "/endpoints", strings.NewReader(`{"url":"bad","description":""}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestEndpointHandler_List_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	now := time.Now().UTC()
	service := &fakeEndpointService{list: []endpoint.WebhookEndpoint{{ID: uuid.New(), TenantID: tenantID, URL: "https://example.com", IsActive: true, CreatedAt: now, UpdatedAt: now, SigningSecretEncrypted: []byte("encrypted")}}}
	router := gin.New()
	router.GET("/endpoints", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewEndpointHandler(service).List(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/endpoints", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if service.listTenantID != tenantID {
		t.Fatalf("tenantID=%v want %v", service.listTenantID, tenantID)
	}
	body := rec.Body.String()
	if strings.Contains(body, "signing_secret") || strings.Contains(body, "encrypted") {
		t.Fatalf("secret leaked: %s", body)
	}
}

func TestEndpointHandler_Get_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{err: endpoint.ErrNotFound}
	router := gin.New()
	router.GET("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/endpoints/"+uuid.NewString(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestEndpointHandler_Get_InvalidID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{}
	router := gin.New()
	router.GET("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Get(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/endpoints/not-a-uuid", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestEndpointHandler_Update_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()
	service := &fakeEndpointService{endpoint: &endpoint.WebhookEndpoint{ID: endpointID, TenantID: tenantID, URL: "https://new.example.com", Description: "new", IsActive: true, CreatedAt: now, UpdatedAt: now}}
	router := gin.New()
	router.PATCH("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewEndpointHandler(service).Update(c)
	})
	req := httptest.NewRequest(http.MethodPatch, "/endpoints/"+endpointID.String(), strings.NewReader(`{"description":"new"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if service.updateInput.TenantID != tenantID || service.updateInput.EndpointID != endpointID {
		t.Fatalf("unexpected ids: %+v", service.updateInput)
	}
	if service.updateInput.Description == nil || *service.updateInput.Description != "new" {
		t.Fatalf("description not passed: %+v", service.updateInput)
	}
	if service.updateInput.URL != nil {
		t.Fatalf("url should be nil when not supplied: %+v", service.updateInput)
	}
}

func TestEndpointHandler_Update_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{}
	router := gin.New()
	router.PATCH("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Update(c)
	})
	req := httptest.NewRequest(http.MethodPatch, "/endpoints/"+uuid.NewString(), strings.NewReader(`{"url":`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestEndpointHandler_Deactivate_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantID := uuid.New()
	endpointID := uuid.New()
	service := &fakeEndpointService{}
	router := gin.New()
	router.DELETE("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: tenantID})
		NewEndpointHandler(service).Deactivate(c)
	})
	req := httptest.NewRequest(http.MethodDelete, "/endpoints/"+endpointID.String(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if service.deactivateCalls != 1 || service.deactivateTID != tenantID || service.deactivateEID != endpointID {
		t.Fatalf("unexpected deactivate call: calls=%d tid=%v eid=%v", service.deactivateCalls, service.deactivateTID, service.deactivateEID)
	}
}

func TestEndpointHandler_Deactivate_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeEndpointService{err: endpoint.ErrNotFound}
	router := gin.New()
	router.DELETE("/endpoints/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{APIKeyID: uuid.New(), TenantID: uuid.New()})
		NewEndpointHandler(service).Deactivate(c)
	})
	req := httptest.NewRequest(http.MethodDelete, "/endpoints/"+uuid.NewString(), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusNotFound)
	}
}
