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
	"github.com/ronishg27/HookForge/internal/delivery"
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

func TestRouter_DeliveryRoutes_RequireAuthentication(t *testing.T) {
	router := NewRouter(RouterDependencies{})

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list deliveries", method: http.MethodGet, path: "/api/v1/deliveries"},
		{name: "get delivery", method: http.MethodGet, path: "/api/v1/deliveries/00000000-0000-0000-0000-000000000001"},
		{name: "list attempts", method: http.MethodGet, path: "/api/v1/deliveries/00000000-0000-0000-0000-000000000001/attempts"},
		{name: "list by event", method: http.MethodGet, path: "/api/v1/events/00000000-0000-0000-0000-000000000001/deliveries"},
		{name: "list by endpoint", method: http.MethodGet, path: "/api/v1/endpoints/00000000-0000-0000-0000-000000000001/deliveries"},
		{name: "replay delivery", method: http.MethodPost, path: "/api/v1/deliveries/00000000-0000-0000-0000-000000000001/replay"},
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

func TestRouter_DeliveryRoutes_RequirePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)

	deliveryID := uuid.New()
	eventID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()

	tests := []struct {
		name            string
		method          string
		path            string
		requiredPerm    apikey.Permission
		deliveryService *fakeDeliveryService
	}{
		{
			name:         "GET /api/v1/deliveries requires deliveries:read",
			method:       http.MethodGet,
			path:         "/api/v1/deliveries",
			requiredPerm: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listResult: []delivery.Delivery{{ID: uuid.New(), TenantID: uuid.New(), Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
		{
			name:         "GET /api/v1/deliveries/:id requires deliveries:read",
			method:       http.MethodGet,
			path:         "/api/v1/deliveries/" + deliveryID.String(),
			requiredPerm: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				getByIDResult: &delivery.Delivery{ID: deliveryID, TenantID: uuid.New(), Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now},
			},
		},
		{
			name:         "GET /api/v1/deliveries/:id/attempts requires deliveries:read",
			method:       http.MethodGet,
			path:         "/api/v1/deliveries/" + deliveryID.String() + "/attempts",
			requiredPerm: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listAttemptsResult: []delivery.DeliveryAttempt{{ID: uuid.New(), DeliveryID: deliveryID, AttemptNumber: 1, StartedAt: now}},
			},
		},
		{
			name:         "GET /api/v1/events/:eventID/deliveries requires deliveries:read",
			method:       http.MethodGet,
			path:         "/api/v1/events/" + eventID.String() + "/deliveries",
			requiredPerm: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listByEventResult: []delivery.Delivery{{ID: uuid.New(), TenantID: uuid.New(), EventID: eventID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
		{
			name:         "GET /api/v1/endpoints/:id/deliveries requires deliveries:read",
			method:       http.MethodGet,
			path:         "/api/v1/endpoints/" + endpointID.String() + "/deliveries",
			requiredPerm: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listByEndpointResult: []delivery.Delivery{{ID: uuid.New(), TenantID: uuid.New(), EndpointID: endpointID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
		{
			name:         "POST /api/v1/deliveries/:id/replay requires deliveries:replay",
			method:       http.MethodPost,
			path:         "/api/v1/deliveries/" + deliveryID.String() + "/replay",
			requiredPerm: apikey.PermissionDeliveriesReplay,
			deliveryService: &fakeDeliveryService{
				replayResult: &delivery.Delivery{ID: uuid.New(), TenantID: uuid.New(), EventID: uuid.New(), EndpointID: uuid.New(), Status: delivery.StatusPending, ReplayOfDeliveryID: &deliveryID, CreatedAt: now, UpdatedAt: now},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" forbidden", func(t *testing.T) {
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
				DeliveryService:     tt.deliveryService,
			})

			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer test-key")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d; body: %s", http.StatusForbidden, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRouter_DeliveryRoutes_Authorized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	deliveryID := uuid.New()
	eventID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()

	tests := []struct {
		name            string
		method          string
		path            string
		permission      apikey.Permission
		deliveryService *fakeDeliveryService
		wantStatus      int
		verify          func(t *testing.T, service *fakeDeliveryService)
	}{
		{
			name:       "GET /api/v1/deliveries succeeds with deliveries:read",
			method:     http.MethodGet,
			path:       "/api/v1/deliveries",
			permission: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
			wantStatus: http.StatusOK,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.listInput.tenantID != tenantID {
					t.Errorf("expected tenantID %v, got %v", tenantID, service.listInput.tenantID)
				}
			},
		},
		{
			name:       "GET /api/v1/deliveries/:id succeeds with deliveries:read",
			method:     http.MethodGet,
			path:       "/api/v1/deliveries/" + deliveryID.String(),
			permission: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				getByIDResult: &delivery.Delivery{ID: deliveryID, TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now},
			},
			wantStatus: http.StatusOK,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.getByIDInput.tenantID != tenantID || service.getByIDInput.deliveryID != deliveryID {
					t.Errorf("args mismatch: tenantID=%v, deliveryID=%v", service.getByIDInput.tenantID, service.getByIDInput.deliveryID)
				}
			},
		},
		{
			name:       "GET /api/v1/deliveries/:id/attempts succeeds with deliveries:read",
			method:     http.MethodGet,
			path:       "/api/v1/deliveries/" + deliveryID.String() + "/attempts",
			permission: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listAttemptsResult: []delivery.DeliveryAttempt{{ID: uuid.New(), DeliveryID: deliveryID, AttemptNumber: 1, StartedAt: now}},
			},
			wantStatus: http.StatusOK,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.listAttemptsInput.tenantID != tenantID || service.listAttemptsInput.deliveryID != deliveryID {
					t.Errorf("args mismatch: tenantID=%v, deliveryID=%v", service.listAttemptsInput.tenantID, service.listAttemptsInput.deliveryID)
				}
			},
		},
		{
			name:       "GET /api/v1/events/:eventID/deliveries succeeds with deliveries:read",
			method:     http.MethodGet,
			path:       "/api/v1/events/" + eventID.String() + "/deliveries",
			permission: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listByEventResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, EventID: eventID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
			wantStatus: http.StatusOK,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.listByEventInput.tenantID != tenantID || service.listByEventInput.eventID != eventID {
					t.Errorf("args mismatch: tenantID=%v, eventID=%v", service.listByEventInput.tenantID, service.listByEventInput.eventID)
				}
			},
		},
		{
			name:       "GET /api/v1/endpoints/:id/deliveries succeeds with deliveries:read",
			method:     http.MethodGet,
			path:       "/api/v1/endpoints/" + endpointID.String() + "/deliveries",
			permission: apikey.PermissionDeliveriesRead,
			deliveryService: &fakeDeliveryService{
				listByEndpointResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
			wantStatus: http.StatusOK,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.listByEndpointInput.tenantID != tenantID || service.listByEndpointInput.endpointID != endpointID {
					t.Errorf("args mismatch: tenantID=%v, endpointID=%v", service.listByEndpointInput.tenantID, service.listByEndpointInput.endpointID)
				}
			},
		},
		{
			name:       "POST /api/v1/deliveries/:id/replay succeeds with deliveries:replay",
			method:     http.MethodPost,
			path:       "/api/v1/deliveries/" + deliveryID.String() + "/replay",
			permission: apikey.PermissionDeliveriesReplay,
			deliveryService: &fakeDeliveryService{
				replayResult: &delivery.Delivery{ID: uuid.New(), TenantID: tenantID, EventID: uuid.New(), EndpointID: uuid.New(), Status: delivery.StatusPending, ReplayOfDeliveryID: &deliveryID, CreatedAt: now, UpdatedAt: now},
			},
			wantStatus: http.StatusCreated,
			verify: func(t *testing.T, service *fakeDeliveryService) {
				if service.replayInput.TenantID != tenantID || service.replayInput.DeliveryID != deliveryID {
					t.Errorf("args mismatch: tenantID=%v, deliveryID=%v", service.replayInput.TenantID, service.replayInput.DeliveryID)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authenticator := &fakeAuthenticator{
				apiKey: &apikey.APIKey{
					ID:          uuid.New(),
					TenantID:    tenantID,
					Permissions: []apikey.Permission{tt.permission},
				},
			}

			router := NewRouter(RouterDependencies{
				APIKeyAuthenticator: authenticator,
				LastUsedUpdater:     &fakeLastUsedUpdater{},
				DeliveryService:     tt.deliveryService,
			})

			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer test-key")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d; body: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}

			if tt.verify != nil {
				tt.verify(t, tt.deliveryService)
			}
		})
	}
}

func TestRouter_DeliveryRoutes_ReadOnlyKeyCannotReplay(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	deliveryID := uuid.New()
	now := time.Now().UTC()

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    tenantID,
			Permissions: []apikey.Permission{apikey.PermissionDeliveriesRead},
		},
	}

	deliveryService := &fakeDeliveryService{
		replayResult: &delivery.Delivery{ID: uuid.New(), TenantID: tenantID, EventID: uuid.New(), EndpointID: uuid.New(), Status: delivery.StatusPending, ReplayOfDeliveryID: &deliveryID, CreatedAt: now, UpdatedAt: now},
	}

	router := NewRouter(RouterDependencies{
		APIKeyAuthenticator: authenticator,
		LastUsedUpdater:     &fakeLastUsedUpdater{},
		DeliveryService:     deliveryService,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/deliveries/"+deliveryID.String()+"/replay", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d; body: %s", http.StatusForbidden, rec.Code, rec.Body.String())
	}
}

func TestRouter_DeliveryRoutes_ReplayOnlyKeyCannotRead(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tenantID := uuid.New()
	deliveryID := uuid.New()
	eventID := uuid.New()
	endpointID := uuid.New()
	now := time.Now().UTC()

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:          uuid.New(),
			TenantID:    tenantID,
			Permissions: []apikey.Permission{apikey.PermissionDeliveriesReplay},
		},
	}

	readOnlyRoutes := []struct {
		name            string
		method          string
		path            string
		deliveryService *fakeDeliveryService
	}{
		{
			name:   "GET /api/v1/deliveries",
			method: http.MethodGet,
			path:   "/api/v1/deliveries",
			deliveryService: &fakeDeliveryService{
				listResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
		{
			name:   "GET /api/v1/deliveries/:id",
			method: http.MethodGet,
			path:   "/api/v1/deliveries/" + deliveryID.String(),
			deliveryService: &fakeDeliveryService{
				getByIDResult: &delivery.Delivery{ID: deliveryID, TenantID: tenantID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now},
			},
		},
		{
			name:   "GET /api/v1/deliveries/:id/attempts",
			method: http.MethodGet,
			path:   "/api/v1/deliveries/" + deliveryID.String() + "/attempts",
			deliveryService: &fakeDeliveryService{
				listAttemptsResult: []delivery.DeliveryAttempt{{ID: uuid.New(), DeliveryID: deliveryID, AttemptNumber: 1, StartedAt: now}},
			},
		},
		{
			name:   "GET /api/v1/events/:eventID/deliveries",
			method: http.MethodGet,
			path:   "/api/v1/events/" + eventID.String() + "/deliveries",
			deliveryService: &fakeDeliveryService{
				listByEventResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, EventID: eventID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
		{
			name:   "GET /api/v1/endpoints/:id/deliveries",
			method: http.MethodGet,
			path:   "/api/v1/endpoints/" + endpointID.String() + "/deliveries",
			deliveryService: &fakeDeliveryService{
				listByEndpointResult: []delivery.Delivery{{ID: uuid.New(), TenantID: tenantID, EndpointID: endpointID, Status: delivery.StatusDelivered, CreatedAt: now, UpdatedAt: now}},
			},
		},
	}

	for _, tt := range readOnlyRoutes {
		t.Run(tt.name, func(t *testing.T) {
			router := NewRouter(RouterDependencies{
				APIKeyAuthenticator: authenticator,
				LastUsedUpdater:     &fakeLastUsedUpdater{},
				DeliveryService:     tt.deliveryService,
			})

			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", "Bearer test-key")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d; body: %s", http.StatusForbidden, rec.Code, rec.Body.String())
			}
		})
	}
}
