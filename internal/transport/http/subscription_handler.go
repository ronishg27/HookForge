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

type SubscriptionService interface {
	Add(ctx context.Context, input endpoint.AddSubscriptionInput) (*endpoint.EndpointSubscription, error)
	List(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID) ([]endpoint.EndpointSubscription, error)
	ReplaceAll(ctx context.Context, input endpoint.ReplaceSubscriptionsInput) error
	Remove(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, eventType string) error
}

type SubscriptionHandler struct {
	service SubscriptionService
}

func NewSubscriptionHandler(service SubscriptionService) *SubscriptionHandler {
	return &SubscriptionHandler{service: service}
}

type addSubscriptionRequest struct {
	EventType string `json:"event_type"`
}

type replaceSubscriptionsRequest struct {
	EventTypes *[]string `json:"event_types"`
}

type subscriptionResponse struct {
	ID         uuid.UUID `json:"id"`
	EndpointID uuid.UUID `json:"endpoint_id"`
	EventType  string    `json:"event_type"`
	CreatedAt  time.Time `json:"created_at"`
}

func (h *SubscriptionHandler) Add(c *gin.Context) {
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

	var request addSubscriptionRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	subscription, err := h.service.Add(c.Request.Context(), endpoint.AddSubscriptionInput{
		TenantID:   identity.TenantID,
		EndpointID: endpointID,
		EventType:  request.EventType,
	})
	if err != nil {
		writeSubscriptionError(c, err, "failed to add subscription")
		return
	}
	if subscription == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to add subscription"})
		return
	}

	c.JSON(http.StatusCreated, newSubscriptionResponse(subscription))
}

func (h *SubscriptionHandler) List(c *gin.Context) {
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

	subscriptions, err := h.service.List(c.Request.Context(), identity.TenantID, endpointID)
	if err != nil {
		writeSubscriptionError(c, err, "failed to list subscriptions")
		return
	}

	response := make([]subscriptionResponse, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		subscriptionCopy := subscription
		response = append(response, newSubscriptionResponse(&subscriptionCopy))
	}

	c.JSON(http.StatusOK, response)
}

func (h *SubscriptionHandler) ReplaceAll(c *gin.Context) {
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

	var request replaceSubscriptionsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if request.EventTypes == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_types is required"})
		return
	}

	if err := h.service.ReplaceAll(c.Request.Context(), endpoint.ReplaceSubscriptionsInput{
		TenantID:   identity.TenantID,
		EndpointID: endpointID,
		EventTypes: *request.EventTypes,
	}); err != nil {
		writeSubscriptionError(c, err, "failed to replace subscriptions")
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *SubscriptionHandler) Remove(c *gin.Context) {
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

	eventType := c.Param("eventType")

	if err := h.service.Remove(c.Request.Context(), identity.TenantID, endpointID, eventType); err != nil {
		writeSubscriptionError(c, err, "failed to remove subscription")
		return
	}

	c.Status(http.StatusNoContent)
}

func newSubscriptionResponse(subscription *endpoint.EndpointSubscription) subscriptionResponse {
	return subscriptionResponse{
		ID:         subscription.ID,
		EndpointID: subscription.EndpointID,
		EventType:  subscription.EventType,
		CreatedAt:  subscription.CreatedAt,
	}
}

func writeSubscriptionError(c *gin.Context, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, endpoint.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, endpoint.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "endpoint not found"})
	case errors.Is(err, endpoint.ErrSubscriptionExists):
		c.JSON(http.StatusConflict, gin.H{"error": "subscription already exists"})
	case errors.Is(err, endpoint.ErrSubscriptionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription not found"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMessage})
	}
}
