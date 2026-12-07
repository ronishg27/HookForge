package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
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
