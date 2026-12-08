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
	"github.com/ronishg27/HookForge/internal/apikey"
)

type fakeAPIKeyManagementService struct {
	issued   *apikey.IssuedKey
	err      error
	tenantID uuid.UUID
	name     string
	keys     []apikey.APIKey
	keyID    uuid.UUID
}

func (f *fakeAPIKeyManagementService) CreateKey(
	_ context.Context,
	tenantID uuid.UUID,
	name string,
	permissions []apikey.Permission,
	actorPermissions []apikey.Permission,
) (*apikey.IssuedKey, error) {
	f.tenantID = tenantID
	f.name = name
	return f.issued, f.err
}

func (f *fakeAPIKeyManagementService) List(
	_ context.Context,
	tenantID uuid.UUID,
) ([]apikey.APIKey, error) {
	f.tenantID = tenantID
	return f.keys, f.err
}

func (f *fakeAPIKeyManagementService) Revoke(
	_ context.Context,
	tenantID,
	keyID uuid.UUID,
) error {
	f.tenantID = tenantID
	f.keyID = keyID
	return f.err
}

func TestAPIKeyHandler_Create_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	keyID := uuid.New()
	createdAt := time.Now().UTC()

	service := &fakeAPIKeyManagementService{
		issued: &apikey.IssuedKey{
			APIKey: apikey.APIKey{
				ID:        keyID,
				TenantID:  tenantID,
				Name:      "Production",
				KeyPrefix: "hf_test",
				KeyHash:   "sensitive-hash",
				CreatedAt: createdAt,
			},
			RawKey: "hf_test_secret",
		},
	}

	router := gin.New()
	router.POST("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Create(c)
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api-keys",
		strings.NewReader(`{"name":"Production"}`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s",
			recorder.Code, http.StatusCreated, recorder.Body.String())
	}

	if service.tenantID != tenantID {
		t.Errorf("tenant ID = %v, want %v", service.tenantID, tenantID)
	}

	if service.name != "Production" {
		t.Errorf("name = %q, want Production", service.name)
	}

	if strings.Contains(recorder.Body.String(), "sensitive-hash") {
		t.Fatal("API key hash must not be exposed")
	}

	if !strings.Contains(recorder.Body.String(), "hf_test_secret") {
		t.Fatal("raw API key should be returned during creation")
	}
}

func TestAPIKeyHandler_Create_Unauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{}
	router := gin.New()
	router.POST("/api-keys", NewAPIKeyHandler(service).Create)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api-keys",
		strings.NewReader(`{"name":"Production"}`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if service.issued != nil || service.tenantID != uuid.Nil {
		t.Fatal("API-key service should not be called")
	}
}

func TestAPIKeyHandler_Create_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{}
	tenantID := uuid.New()

	router := gin.New()
	router.POST("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Create(c)
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api-keys",
		strings.NewReader(`{"name":`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if service.tenantID != uuid.Nil {
		t.Fatal("API-key service should not be called")
	}
}

func TestAPIKeyHandler_Create_InvalidInput(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{
		err: apikey.ErrInvalidInput,
	}

	router := gin.New()
	router.POST("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: uuid.New(),
		})
		NewAPIKeyHandler(service).Create(c)
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api-keys",
		strings.NewReader(`{"name":""}`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if service.tenantID == uuid.Nil {
		t.Fatal("expected API-key service to be called")
	}
}

func TestAPIKeyHandler_Create_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{
		err: errors.New("database connection failed"),
	}

	router := gin.New()
	router.POST("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: uuid.New(),
		})
		NewAPIKeyHandler(service).Create(c)
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api-keys",
		strings.NewReader(`{"name":"Production"}`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	if strings.Contains(recorder.Body.String(), "database connection failed") {
		t.Fatal("internal error details should not be exposed")
	}
}

func TestAPIKeyHandler_List_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	keyID := uuid.New()
	createdAt := time.Now().UTC()

	service := &fakeAPIKeyManagementService{
		keys: []apikey.APIKey{
			{
				ID:        keyID,
				TenantID:  tenantID,
				Name:      "Production",
				KeyPrefix: "hf_test",
				KeyHash:   "sensitive-hash",
				CreatedAt: createdAt,
			},
		},
	}

	router := gin.New()
	router.GET("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).List(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api-keys", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s",
			recorder.Code, http.StatusOK, recorder.Body.String())
	}

	if !strings.Contains(recorder.Body.String(), "Production") {
		t.Fatal("response should contain API key name")
	}

	if strings.Contains(recorder.Body.String(), "sensitive-hash") {
		t.Fatal("API key hash must not be exposed")
	}

	if service.tenantID != tenantID {
		t.Errorf("tenant ID = %v, want %v", service.tenantID, tenantID)
	}
}

func TestAPIKeyHandler_List_Unauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{}
	router := gin.New()
	router.GET("/api-keys", NewAPIKeyHandler(service).List)

	req := httptest.NewRequest(http.MethodGet, "/api-keys", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d",
			recorder.Code, http.StatusUnauthorized)
	}

	if service.tenantID != uuid.Nil {
		t.Fatal("service should not be called")
	}
}

func TestAPIKeyHandler_List_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	service := &fakeAPIKeyManagementService{
		err: errors.New("database connection failed"),
	}

	router := gin.New()
	router.GET("/api-keys", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).List(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api-keys", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d",
			recorder.Code, http.StatusInternalServerError)
	}

	if strings.Contains(recorder.Body.String(), "database connection failed") {
		t.Fatal("internal error should not be exposed")
	}
}

func TestAPIKeyHandler_Revoke_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	keyID := uuid.New()

	service := &fakeAPIKeyManagementService{}

	router := gin.New()
	router.DELETE("/api-keys/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Revoke(c)
	})

	req := httptest.NewRequest(
		http.MethodDelete,
		"/api-keys/"+keyID.String(),
		nil,
	)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body: %s",
			recorder.Code, http.StatusNoContent, recorder.Body.String())
	}

	if service.tenantID != tenantID {
		t.Errorf("tenant ID = %v, want %v", service.tenantID, tenantID)
	}

	if service.keyID != keyID {
		t.Errorf("key ID = %v, want %v", service.keyID, keyID)
	}
}

func TestAPIKeyHandler_Revoke_Unauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service := &fakeAPIKeyManagementService{}
	router := gin.New()
	router.DELETE("/api-keys/:id", NewAPIKeyHandler(service).Revoke)

	req := httptest.NewRequest(http.MethodDelete, "/api-keys/"+uuid.NewString(), nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if service.keyID != uuid.Nil {
		t.Fatal("service should not be called")
	}
}

func TestAPIKeyHandler_Revoke_InvalidID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	service := &fakeAPIKeyManagementService{}

	router := gin.New()
	router.DELETE("/api-keys/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Revoke(c)
	})

	req := httptest.NewRequest(http.MethodDelete, "/api-keys/not-a-uuid", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if service.keyID != uuid.Nil {
		t.Fatal("service should not be called")
	}
}

func TestAPIKeyHandler_Revoke_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	service := &fakeAPIKeyManagementService{
		err: apikey.ErrNotFound,
	}

	router := gin.New()
	router.DELETE("/api-keys/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Revoke(c)
	})

	req := httptest.NewRequest(
		http.MethodDelete,
		"/api-keys/"+uuid.NewString(),
		nil,
	)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestAPIKeyHandler_Revoke_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	service := &fakeAPIKeyManagementService{
		err: errors.New("database connection failed"),
	}

	router := gin.New()
	router.DELETE("/api-keys/:id", func(c *gin.Context) {
		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID: uuid.New(),
			TenantID: tenantID,
		})
		NewAPIKeyHandler(service).Revoke(c)
	})

	req := httptest.NewRequest(
		http.MethodDelete,
		"/api-keys/"+uuid.NewString(),
		nil,
	)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	if strings.Contains(recorder.Body.String(), "database connection failed") {
		t.Fatal("internal error should not be exposed")
	}
}
