package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/delivery"
)

type DeliveryService interface {
	GetByID(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) (*delivery.Delivery, error)
	ListByTenantID(ctx context.Context, tenantID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error)
	ListByEventID(ctx context.Context, tenantID uuid.UUID, eventID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error)
	ListByEndpointID(ctx context.Context, tenantID uuid.UUID, endpointID uuid.UUID, filters delivery.ListFilters) ([]delivery.Delivery, error)
	ListAttempts(ctx context.Context, tenantID uuid.UUID, deliveryID uuid.UUID) ([]delivery.DeliveryAttempt, error)
	ReplayDelivery(ctx context.Context, input delivery.ReplayDeliveryInput) (*delivery.Delivery, error)
}

type DeliveryHandler struct {
	service DeliveryService
}

func NewDeliveryHandler(service DeliveryService) *DeliveryHandler {
	return &DeliveryHandler{service: service}
}

type deliveryListQuery struct {
	Limit           int    `form:"limit"`
	Status          string `form:"status"`
	CursorCreatedAt string `form:"cursor_created_at"`
	CursorID        string `form:"cursor_id"`
}

func (h *DeliveryHandler) parseListQuery(c *gin.Context) (delivery.ListFilters, error) {
	var q deliveryListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		return delivery.ListFilters{}, err
	}

	filters := delivery.ListFilters{}

	if q.Limit < 0 {
		return delivery.ListFilters{}, errors.New("limit must be non-negative")
	}
	if q.Limit == 0 {
		filters.Limit = 20
	} else if q.Limit > 100 {
		filters.Limit = 100
	} else {
		filters.Limit = q.Limit
	}

	if q.Status != "" {
		status := delivery.DeliveryStatus(q.Status)
		switch status {
		case delivery.StatusPending, delivery.StatusProcessing, delivery.StatusRetryScheduled, delivery.StatusDelivered, delivery.StatusFailed:
			filters.Status = &status
		default:
			return delivery.ListFilters{}, errors.New("invalid status value")
		}
	}

	hasCursorCreatedAt := q.CursorCreatedAt != ""
	hasCursorID := q.CursorID != ""

	if hasCursorCreatedAt != hasCursorID {
		return delivery.ListFilters{}, errors.New("cursor_created_at and cursor_id must be provided together")
	}

	if hasCursorCreatedAt {
		t, err := time.Parse(time.RFC3339, q.CursorCreatedAt)
		if err != nil {
			return delivery.ListFilters{}, errors.New("invalid cursor_created_at format, must be RFC3339")
		}
		filters.CursorCreatedAt = &t

		id, err := uuid.Parse(q.CursorID)
		if err != nil {
			return delivery.ListFilters{}, errors.New("invalid cursor_id format, must be UUID")
		}
		filters.CursorID = &id
	}

	return filters, nil
}

type deliveryResponse struct {
	ID                 uuid.UUID  `json:"id"`
	TenantID           uuid.UUID  `json:"tenant_id"`
	EventID            uuid.UUID  `json:"event_id"`
	EndpointID         uuid.UUID  `json:"endpoint_id"`
	Status             string     `json:"status"`
	AttemptCount       int        `json:"attempt_count"`
	NextAttemptAt      *time.Time `json:"next_attempt_at,omitempty"`
	CompletedAt        *time.Time `json:"completed_at"`
	ReplayOfDeliveryID *uuid.UUID `json:"replay_of_delivery_id"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type deliveryAttemptResponse struct {
	ID             uuid.UUID  `json:"id"`
	DeliveryID     uuid.UUID  `json:"delivery_id"`
	AttemptNumber  int        `json:"attempt_number"`
	ResponseStatus *int       `json:"response_status"`
	ResponseBody   *string    `json:"response_body"`
	ErrorMessage   *string    `json:"error_message"`
	DurationMS     *int64     `json:"duration_ms"`
	StartedAt      time.Time  `json:"started_at"`
	CompletedAt    *time.Time `json:"completed_at"`
}

func (h *DeliveryHandler) List(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	filters, err := h.parseListQuery(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deliveries, err := h.service.ListByTenantID(c.Request.Context(), identity.TenantID, filters)
	if err != nil {
		writeDeliveryError(c, err, "failed to list deliveries")
		return
	}

	response := make([]deliveryResponse, 0, len(deliveries))
	for _, d := range deliveries {
		dCopy := d
		response = append(response, newDeliveryResponse(&dCopy))
	}
	c.JSON(http.StatusOK, response)
}

func (h *DeliveryHandler) Get(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	deliveryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery ID"})
		return
	}

	d, err := h.service.GetByID(c.Request.Context(), identity.TenantID, deliveryID)
	if err != nil {
		writeDeliveryError(c, err, "failed to get delivery")
		return
	}
	if d == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get delivery"})
		return
	}

	c.JSON(http.StatusOK, newDeliveryResponse(d))
}

func (h *DeliveryHandler) ListByEvent(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	eventID, err := uuid.Parse(c.Param("eventID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event ID"})
		return
	}

	filters, err := h.parseListQuery(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deliveries, err := h.service.ListByEventID(c.Request.Context(), identity.TenantID, eventID, filters)
	if err != nil {
		writeDeliveryError(c, err, "failed to list deliveries")
		return
	}

	response := make([]deliveryResponse, 0, len(deliveries))
	for _, d := range deliveries {
		dCopy := d
		response = append(response, newDeliveryResponse(&dCopy))
	}
	c.JSON(http.StatusOK, response)
}

func (h *DeliveryHandler) ListByEndpoint(c *gin.Context) {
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

	filters, err := h.parseListQuery(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deliveries, err := h.service.ListByEndpointID(c.Request.Context(), identity.TenantID, endpointID, filters)
	if err != nil {
		writeDeliveryError(c, err, "failed to list deliveries")
		return
	}

	response := make([]deliveryResponse, 0, len(deliveries))
	for _, d := range deliveries {
		dCopy := d
		response = append(response, newDeliveryResponse(&dCopy))
	}
	c.JSON(http.StatusOK, response)
}

func (h *DeliveryHandler) ListAttempts(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	deliveryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery ID"})
		return
	}

	attempts, err := h.service.ListAttempts(c.Request.Context(), identity.TenantID, deliveryID)
	if err != nil {
		writeDeliveryError(c, err, "failed to list attempts")
		return
	}

	response := make([]deliveryAttemptResponse, 0, len(attempts))
	for _, a := range attempts {
		aCopy := a
		response = append(response, newAttemptResponse(&aCopy))
	}
	c.JSON(http.StatusOK, response)
}

func (h *DeliveryHandler) Replay(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	deliveryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery ID"})
		return
	}

	replayed, err := h.service.ReplayDelivery(c.Request.Context(), delivery.ReplayDeliveryInput{
		TenantID:   identity.TenantID,
		DeliveryID: deliveryID,
	})
	if err != nil {
		writeDeliveryError(c, err, "failed to replay delivery")
		return
	}
	if replayed == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to replay delivery"})
		return
	}

	c.JSON(http.StatusCreated, newDeliveryResponse(replayed))
}

func newDeliveryResponse(d *delivery.Delivery) deliveryResponse {
	return deliveryResponse{
		ID:                 d.ID,
		TenantID:           d.TenantID,
		EventID:            d.EventID,
		EndpointID:         d.EndpointID,
		Status:             string(d.Status),
		AttemptCount:       d.AttemptCount,
		NextAttemptAt:      d.NextAttemptAt,
		CompletedAt:        d.CompletedAt,
		ReplayOfDeliveryID: d.ReplayOfDeliveryID,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

func newAttemptResponse(a *delivery.DeliveryAttempt) deliveryAttemptResponse {
	return deliveryAttemptResponse{
		ID:             a.ID,
		DeliveryID:     a.DeliveryID,
		AttemptNumber:  a.AttemptNumber,
		ResponseStatus: a.ResponseStatus,
		ResponseBody:   a.ResponseBody,
		ErrorMessage:   a.ErrorMessage,
		DurationMS:     a.DurationMS,
		StartedAt:      a.StartedAt,
		CompletedAt:    a.CompletedAt,
	}
}

func writeDeliveryError(c *gin.Context, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, delivery.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, delivery.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
	case errors.Is(err, delivery.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"error": "delivery is not eligible for replay"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMessage})
	}
}
