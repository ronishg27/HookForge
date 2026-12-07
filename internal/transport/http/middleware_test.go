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

type fakeAuthenticator struct {
	apiKey *apikey.APIKey
	err    error
}

func (f *fakeAuthenticator) Validate(
	_ context.Context,
	_ string,
) (*apikey.APIKey, error) {
	return f.apiKey, f.err
}

type fakeLastUsedUpdater struct {
	err       error
	updatedID uuid.UUID
	calls     int
}

func (f *fakeLastUsedUpdater) UpdateLastUsed(
	_ context.Context,
	keyID uuid.UUID,
) error {
	f.calls++
	f.updatedID = keyID
	return f.err
}

func TestAPIKeyAuth_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	keyID := uuid.New()
	tenantID := uuid.New()

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:       keyID,
			TenantID: tenantID,
		},
	}
	updater := &fakeLastUsedUpdater{}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		identity, ok := AuthenticatedAPIKey(c)
		if !ok {
			t.Fatal("expected authenticated identity")
		}

		if identity.APIKeyID != keyID {
			t.Errorf("API key ID = %v, want %v", identity.APIKeyID, keyID)
		}

		if identity.TenantID != tenantID {
			t.Errorf("tenant ID = %v, want %v", identity.TenantID, tenantID)
		}

		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if updater.calls != 1 {
		t.Errorf("UpdateLastUsed calls = %d, want 1", updater.calls)
	}

	if updater.updatedID != keyID {
		t.Errorf("updated key ID = %v, want %v", updater.updatedID, keyID)
	}
}

func TestAPIKeyAuth_MissingAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{}
	updater := &fakeLastUsedUpdater{}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if updater.calls != 0 {
		t.Errorf("UpdateLastUsed calls = %d, want 0", updater.calls)
	}
}

func TestAPIKeyAuth_InvalidKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		err: apikey.ErrInvalidKey,
	}
	updater := &fakeLastUsedUpdater{}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer invalid-key")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestAPIKeyAuth_ValidationDatabaseError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		err: errors.New("database unavailable"),
	}
	updater := &fakeLastUsedUpdater{}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
}

func TestAPIKeyAuth_LastUsedUpdateError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID:       uuid.New(),
			TenantID: uuid.New(),
		},
	}
	updater := &fakeLastUsedUpdater{
		err: errors.New("database unavailable"),
	}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	if updater.calls != 1 {
		t.Errorf("UpdateLastUsed calls = %d, want 1", updater.calls)
	}
}

func TestAPIKeyAuth_InvalidIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	authenticator := &fakeAuthenticator{
		apiKey: &apikey.APIKey{
			ID: uuid.New(),
			// Missing tenant ID.
		},
	}
	updater := &fakeLastUsedUpdater{}

	router := gin.New()
	router.Use(APIKeyAuth(authenticator, updater))
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if updater.calls != 0 {
		t.Errorf("UpdateLastUsed calls = %d, want 0", updater.calls)
	}
}
