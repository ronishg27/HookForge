package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/apikey"
)

type fakeDatabaseHealthChecker struct {
	err error
	db  DatabaseHealthChecker
}

func (f *fakeDatabaseHealthChecker) Ping(ctx context.Context) error {
	return f.err
}

func TestRouter_Health(t *testing.T) {
	router := NewRouter(RouterDependencies{})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestRouter_Ready(t *testing.T) {
	tests := []struct {
		name           string
		db             DatabaseHealthChecker
		expectedStatus int
	}{
		{
			name:           "database available",
			db:             &fakeDatabaseHealthChecker{},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "database unavailable",
			db:             &fakeDatabaseHealthChecker{err: errors.New("connection failed")},
			expectedStatus: http.StatusServiceUnavailable,
		},
		{
			name:           "database missing",
			db:             nil,
			expectedStatus: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := NewRouter(RouterDependencies{
				Database: tt.db,
			})

			req := httptest.NewRequest(http.MethodGet, "/ready", nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Fatalf(
					"expected status %d, got %d",
					tt.expectedStatus,
					rec.Code,
				)
			}
		})
	}
}

func TestRouter_APIKeyRoutes_RequireAuthentication(t *testing.T) {
	router := NewRouter(RouterDependencies{})

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{
			name:   "create API key",
			method: http.MethodPost,
			path:   "/api/v1/api-keys",
		},
		{
			name:   "list API keys",
			method: http.MethodGet,
			path:   "/api/v1/api-keys",
		},
		{
			name:   "revoke API key",
			method: http.MethodDelete,
			path:   "/api/v1/api-keys/" + "00000000-0000-0000-0000-000000000001",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected status %d, got %d; body: %s",
					http.StatusUnauthorized,
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestRouter_APIKeyRoutes_RequirePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    uuid.New(),
			Permissions: []apikey.Permission{},
		},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator: authenticator,
		LastUsedUpdater:     &fakeLastUsedUpdater{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusForbidden,
			rec.Code,
			rec.Body.String(),
		)
	}

}

func TestRouter_APIKeyRoutes_Authorized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:       uuid.New(),
			TenantID: uuid.New(),
			Permissions: []apikey.Permission{
				apikey.PermissionAPIKeysRead,
			},
		},
	}

	apiKeyService := &fakeAPIKeyManagementService{
		keys: []apikey.APIKey{},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator:     authenticator,
		LastUsedUpdater:         &fakeLastUsedUpdater{},
		APIKeyManagementService: apiKeyService,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if apiKeyService.tenantID != authenticator.apiKey.TenantID {
		t.Error("expected List to be called with authenticated tenant ID")
	}
}

func TestRouter_EventsRoute_RequiresPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    uuid.New(),
			Permissions: []apikey.Permission{},
		},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator: authenticator,
		LastUsedUpdater:     &fakeLastUsedUpdater{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusForbidden,
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestRouter_CreateAPIKeyRoute_RequiresPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    uuid.New(),
			Permissions: []apikey.Permission{},
		},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator: authenticator,
		LastUsedUpdater:     &fakeLastUsedUpdater{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusForbidden,
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestRouter_RevokeAPIKeyRoute_RequiresPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    uuid.New(),
			Permissions: []apikey.Permission{},
		},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator: authenticator,
		LastUsedUpdater:     &fakeLastUsedUpdater{},
	})

	req := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/api-keys/"+uuid.NewString(),
		nil,
	)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusForbidden,
			rec.Code,
			rec.Body.String(),
		)
	}
}
