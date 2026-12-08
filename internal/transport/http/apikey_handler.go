package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/apikey"
)

type APIKeyManagementService interface {
	CreateKey(
		ctx context.Context,
		tenantID uuid.UUID,
		name string,
		permissions []apikey.Permission,
		actorPermissions []apikey.Permission,
	) (*apikey.IssuedKey, error)

	List(
		ctx context.Context,
		tenantID uuid.UUID,
	) ([]apikey.APIKey, error)

	Revoke(
		ctx context.Context,
		tenantID,
		keyID uuid.UUID,
	) error
}

type APIKeyHandler struct {
	service APIKeyManagementService
}

type createdAPIKeyRequest struct {
	Name        string              `json:"name"`
	Permissions []apikey.Permission `json:"permissions"`
}

type createdAPIKeyResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	KeyPrefix string    `json:"key_prefix"`
	APIKey    string    `json:"api_key"`
	CreatedAt time.Time `json:"created_at"`
}

type listAPIKeyResponse struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

func NewAPIKeyHandler(service APIKeyManagementService) *APIKeyHandler {
	return &APIKeyHandler{service: service}
}

func (h *APIKeyHandler) Create(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "unauthorized",
		})
		return
	}

	var request createdAPIKeyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid request body",
		})
		return
	}

	issued, err := h.service.CreateKey(
		c.Request.Context(),
		identity.TenantID,
		request.Name,
		request.Permissions,
		identity.Permissions,
	)

	if err != nil {
		if errors.Is(err, apikey.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": err.Error(),
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to create API key",
		})
		return
	}

	c.JSON(http.StatusCreated, createdAPIKeyResponse{
		ID:        issued.APIKey.ID,
		Name:      issued.APIKey.Name,
		KeyPrefix: issued.APIKey.KeyPrefix,
		CreatedAt: issued.APIKey.CreatedAt,
		APIKey:    issued.RawKey,
	})

}

func (h *APIKeyHandler) List(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "unauthorized",
		})
		return
	}

	keys, err := h.service.List(c.Request.Context(), identity.TenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to list API keys",
		})
		return
	}

	response := make([]listAPIKeyResponse, 0, len(keys))
	// Iterate over the keys and create a response for each key to avoid exposing the raw API key in the response.
	for _, key := range keys {
		response = append(response, listAPIKeyResponse{
			ID:         key.ID,
			Name:       key.Name,
			KeyPrefix:  key.KeyPrefix,
			CreatedAt:  key.CreatedAt,
			LastUsedAt: key.LastUsedAt,
			RevokedAt:  key.RevokedAt,
		})
	}
	c.JSON(http.StatusOK, response)
}

func (h *APIKeyHandler) Revoke(c *gin.Context) {
	// authenticate the request
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "unauthorized",
		})
		return
	}

	// parse the key ID from the request parameters
	keyID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid key ID",
		})
		return
	}

	err = h.service.Revoke(
		c.Request.Context(),
		identity.TenantID,
		keyID,
	)

	if err != nil {
		if errors.Is(err, apikey.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "API key not found",
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to revoke API key",
		})
		return
	}

	c.Status(http.StatusNoContent)
}
