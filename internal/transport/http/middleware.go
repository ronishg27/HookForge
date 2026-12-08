package http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/apikey"
)

const authenticatedAPIKeyContextKey = "authenticated_api_key"

type APIKeyAuthenticator interface {
	Validate(ctx context.Context, rawKey string) (*apikey.APIKey, error)
}

type APIKeyLastUsedUpdater interface {
	UpdateLastUsed(ctx context.Context, keyID uuid.UUID) error
}

type AuthenticatedIdentity struct {
	APIKeyID    uuid.UUID
	TenantID    uuid.UUID
	Permissions []apikey.Permission
}

func APIKeyAuth(
	authenticator APIKeyAuthenticator,
	lastUsedUpdater APIKeyLastUsedUpdater,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		parts := strings.Fields(header)

		if len(parts) != 2 ||
			!strings.EqualFold(parts[0], "Bearer") ||
			parts[1] == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "missing or invalid authorization credentials",
			})
			return
		}

		apiKey, err := authenticator.Validate(c.Request.Context(), parts[1])
		if err != nil {
			if errors.Is(err, apikey.ErrInvalidKey) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"error": "invalid API key",
				})
				return
			}

			c.AbortWithStatusJSON(
				http.StatusInternalServerError,
				gin.H{
					"error": "authentication failed",
				},
			)
			return
		}

		if apiKey == nil || apiKey.ID == uuid.Nil || apiKey.TenantID == uuid.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid api key",
			})
			return
		}

		if err := lastUsedUpdater.UpdateLastUsed(
			c.Request.Context(),
			apiKey.ID,
		); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": "authentication failed",
			})
			return
		}

		c.Set(authenticatedAPIKeyContextKey, AuthenticatedIdentity{
			APIKeyID:    apiKey.ID,
			TenantID:    apiKey.TenantID,
			Permissions: append([]apikey.Permission(nil), apiKey.Permissions...),
		})
		c.Next()
	}
}

func AuthenticatedAPIKey(c *gin.Context) (AuthenticatedIdentity, bool) {
	value, exists := c.Get(authenticatedAPIKeyContextKey)
	if !exists {
		return AuthenticatedIdentity{}, false
	}
	apiKey, ok := value.(AuthenticatedIdentity)

	return apiKey, ok
}

func RequirePermission(permission apikey.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, ok := AuthenticatedAPIKey(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "unauthorized",
			})
			return
		}

		if slices.Contains(identity.Permissions, permission) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": "insufficient permissions",
		})

	}
}
