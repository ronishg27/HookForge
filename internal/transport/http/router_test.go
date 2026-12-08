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
	"github.com/ronishg27/HookForge/internal/endpoint"
)

type fakeDatabaseHealthChecker struct {
	err error
	// db  DatabaseHealthChecker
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

func TestRouter_EndpointRoutes_RequireAuthentication(t *testing.T) {
	router := NewRouter(RouterDependencies{})

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "create endpoint", method: http.MethodPost, path: "/api/v1/endpoints"},
		{name: "list endpoints", method: http.MethodGet, path: "/api/v1/endpoints"},
		{name: "get endpoint", method: http.MethodGet, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001"},
		{name: "patch endpoint", method: http.MethodPatch, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001"},
		{name: "delete endpoint", method: http.MethodDelete, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected status %d, got %d; body: %s", http.StatusUnauthorized, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRouter_EndpointRoutes_RequirePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator := &fakeAuthenticator{apiKey: &apikey.APIKey{ID: uuid.New(), TenantID: uuid.New(), Permissions: []apikey.Permission{}}}
	router := NewRouter(RouterDependencies{APIKeyAuthenticator: authenticator, LastUsedUpdater: &fakeLastUsedUpdater{}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/endpoints", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d; body: %s", http.StatusForbidden, rec.Code, rec.Body.String())
	}
}

func TestRouter_SubscriptionRoutes_RequireAuthentication(t *testing.T) {
	router := NewRouter(RouterDependencies{})

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list subscriptions", method: http.MethodGet, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001/subscriptions"},
		{name: "replace subscriptions", method: http.MethodPut, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001/subscriptions"},
		{name: "remove subscription", method: http.MethodDelete, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001/subscriptions/user.created"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected status %d, got %d; body: %s", http.StatusUnauthorized, rec.Code, rec.Body.String())
			}
		})
	}
}
func TestRouter_EndpointAndSubscriptionRoutes_Permissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	endpointID := "00000000-0000-0000-0000-000000000001"
	now := time.Now().UTC()

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		permission apikey.Permission
		deps       RouterDependencies
		wantStatus int
	}{
		{name: "POST endpoints requires write", method: http.MethodPost, path: "/api/v1/endpoints", body: `{"url":"https://example.com","description":""}`, permission: apikey.PermissionEndpointsWrite, deps: RouterDependencies{EndpointService: &fakeEndpointService{createResult: &endpoint.CreateEndpointResult{Endpoint: &endpoint.WebhookEndpoint{ID: uuid.New(), URL: "https://example.com", IsActive: true, CreatedAt: now, UpdatedAt: now}, SigningSecret: "whsec_test"}}}, wantStatus: http.StatusCreated},
		{name: "GET endpoints requires read", method: http.MethodGet, path: "/api/v1/endpoints", permission: apikey.PermissionEndpointsRead, deps: RouterDependencies{EndpointService: &fakeEndpointService{list: []endpoint.WebhookEndpoint{}}}, wantStatus: http.StatusOK},
		{name: "GET endpoint by id requires read", method: http.MethodGet, path: "/api/v1/endpoints/" + endpointID, permission: apikey.PermissionEndpointsRead, deps: RouterDependencies{EndpointService: &fakeEndpointService{endpoint: &endpoint.WebhookEndpoint{ID: uuid.MustParse(endpointID), URL: "https://example.com", IsActive: true, CreatedAt: now, UpdatedAt: now}}}, wantStatus: http.StatusOK},
		{name: "PATCH endpoint requires write", method: http.MethodPatch, path: "/api/v1/endpoints/" + endpointID, body: `{"description":"x"}`, permission: apikey.PermissionEndpointsWrite, deps: RouterDependencies{EndpointService: &fakeEndpointService{endpoint: &endpoint.WebhookEndpoint{ID: uuid.MustParse(endpointID), URL: "https://example.com", Description: "x", IsActive: true, CreatedAt: now, UpdatedAt: now}}}, wantStatus: http.StatusOK},
		{name: "DELETE endpoint requires write", method: http.MethodDelete, path: "/api/v1/endpoints/" + endpointID, permission: apikey.PermissionEndpointsWrite, deps: RouterDependencies{EndpointService: &fakeEndpointService{}}, wantStatus: http.StatusNoContent},
		{name: "GET subscriptions requires read", method: http.MethodGet, path: "/api/v1/endpoints/" + endpointID + "/subscriptions", permission: apikey.PermissionSubscriptionsRead, deps: RouterDependencies{SubscriptionService: &fakeSubscriptionService{listResult: []endpoint.EndpointSubscription{}}}, wantStatus: http.StatusOK},
		{name: "PUT subscriptions requires write", method: http.MethodPut, path: "/api/v1/endpoints/" + endpointID + "/subscriptions", body: `{"event_types":["user.created"]}`, permission: apikey.PermissionSubscriptionsWrite, deps: RouterDependencies{SubscriptionService: &fakeSubscriptionService{}}, wantStatus: http.StatusNoContent},
		{name: "DELETE subscription requires write", method: http.MethodDelete, path: "/api/v1/endpoints/" + endpointID + "/subscriptions/user.created", permission: apikey.PermissionSubscriptionsWrite, deps: RouterDependencies{SubscriptionService: &fakeSubscriptionService{}}, wantStatus: http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name+" forbidden", func(t *testing.T) {
			deps := tt.deps
			deps.APIKeyAuthenticator = &fakeAuthenticator{apiKey: &apikey.APIKey{ID: uuid.New(), TenantID: uuid.New(), Permissions: []apikey.Permission{}}}
			deps.LastUsedUpdater = &fakeLastUsedUpdater{}
			router := NewRouter(deps)

			var bodyReader *strings.Reader
			if tt.body != "" {
				bodyReader = strings.NewReader(tt.body)
			} else {
				bodyReader = strings.NewReader("")
			}
			req := httptest.NewRequest(tt.method, tt.path, bodyReader)
			req.Header.Set("Authorization", "Bearer test-key")
			if tt.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d; body: %s", http.StatusForbidden, rec.Code, rec.Body.String())
			}
		})

		t.Run(tt.name+" allowed", func(t *testing.T) {
			deps := tt.deps
			deps.APIKeyAuthenticator = &fakeAuthenticator{apiKey: &apikey.APIKey{ID: uuid.New(), TenantID: uuid.New(), Permissions: []apikey.Permission{tt.permission}}}
			deps.LastUsedUpdater = &fakeLastUsedUpdater{}
			router := NewRouter(deps)

			var bodyReader *strings.Reader
			if tt.body != "" {
				bodyReader = strings.NewReader(tt.body)
			} else {
				bodyReader = strings.NewReader("")
			}
			req := httptest.NewRequest(tt.method, tt.path, bodyReader)
			req.Header.Set("Authorization", "Bearer test-key")
			if tt.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d; body: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}
