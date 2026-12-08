package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/endpoint"
)

type EndpointService interface {
	CreateEndpoint(ctx context.Context, input endpoint.CreateEndpointInput) (*endpoint.CreateEndpointResult, error)
	GetByID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) (*endpoint.WebhookEndpoint, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]endpoint.WebhookEndpoint, error)
	UpdateEndpoint(ctx context.Context, input endpoint.UpdateEndpointInput) (*endpoint.WebhookEndpoint, error)
	DeactivateEndpoint(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) error
}

type EndpointHandler struct {
	service EndpointService
}

func NewEndpointHandler(service EndpointService) *EndpointHandler {
	return &EndpointHandler{service: service}
}

type createEndpointRequest struct {
	URL         string `json:"url"`
	Description string `json:"description"`
}

type updateEndpointRequest struct {
	URL         *string `json:"url"`
	Description *string `json:"description"`
}

type endpointResponse struct {
	ID          uuid.UUID `json:"id"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type createEndpointResponse struct {
	endpointResponse
	SigningSecret string `json:"signing_secret"`
}

func (h *EndpointHandler) Create(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var request createEndpointRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	result, err := h.service.CreateEndpoint(c.Request.Context(), endpoint.CreateEndpointInput{
		TenantID:    identity.TenantID,
		URL:         request.URL,
		Description: request.Description,
	})
	if err != nil {
		writeEndpointError(c, err, "failed to create endpoint")
		return
	}
	if result == nil || result.Endpoint == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create endpoint"})
		return
	}

	c.JSON(http.StatusCreated, createEndpointResponse{
		endpointResponse: newEndpointResponse(result.Endpoint),
		SigningSecret:    result.SigningSecret,
	})
}

func (h *EndpointHandler) List(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	endpoints, err := h.service.List(c.Request.Context(), identity.TenantID)
	if err != nil {
		writeEndpointError(c, err, "failed to list endpoints")
		return
	}

	response := make([]endpointResponse, 0, len(endpoints))
	for _, ep := range endpoints {
		epCopy := ep
		response = append(response, newEndpointResponse(&epCopy))
	}

	c.JSON(http.StatusOK, response)
}

func (h *EndpointHandler) Get(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	endpointID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid endpoint ID"})
		return
	}

	ep, err := h.service.GetByID(c.Request.Context(), identity.TenantID, endpointID)
	if err != nil {
		writeEndpointError(c, err, "failed to get endpoint")
		return
	}
	if ep == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get endpoint"})
		return
	}

	c.JSON(http.StatusOK, newEndpointResponse(ep))
}

func (h *EndpointHandler) Update(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	endpointID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid endpoint ID"})
		return
	}

	var request updateEndpointRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ep, err := h.service.UpdateEndpoint(c.Request.Context(), endpoint.UpdateEndpointInput{
		TenantID:    identity.TenantID,
		EndpointID:  endpointID,
		URL:         request.URL,
		Description: request.Description,
	})
	if err != nil {
		writeEndpointError(c, err, "failed to update endpoint")
		return
	}
	if ep == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update endpoint"})
		return
	}

	c.JSON(http.StatusOK, newEndpointResponse(ep))
}

func (h *EndpointHandler) Deactivate(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	endpointID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid endpoint ID"})
		return
	}

	if err := h.service.DeactivateEndpoint(c.Request.Context(), identity.TenantID, endpointID); err != nil {
		writeEndpointError(c, err, "failed to deactivate endpoint")
		return
	}

	c.Status(http.StatusNoContent)
}

func newEndpointResponse(ep *endpoint.WebhookEndpoint) endpointResponse {
	return endpointResponse{
		ID:          ep.ID,
		URL:         ep.URL,
		Description: ep.Description,
		IsActive:    ep.IsActive,
		CreatedAt:   ep.CreatedAt,
		UpdatedAt:   ep.UpdatedAt,
	}
}

func writeEndpointError(c *gin.Context, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, endpoint.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, endpoint.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "endpoint not found"})
	case errors.Is(err, endpoint.ErrSecretManagerUnavailable):
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMessage})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMessage})
	}
}
