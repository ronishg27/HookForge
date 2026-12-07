package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronishg27/HookForge/internal/ingestion"
)

type EventIngestionService interface {
	IngestEvent(
		ctx context.Context,
		input *ingestion.IngestEventInput,
	) (*ingestion.IngestEventResult, error)
}

type EventHandler struct {
	service EventIngestionService
}

func NewEventHandler(service EventIngestionService) *EventHandler {
	return &EventHandler{service: service}
}

type ingestEventRequest struct {
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
}

type ingestEventResponse struct {
	EventID           uuid.UUID `json:"event_id"`
	EventType         string    `json:"event_type"`
	Status            string    `json:"status"`
	DeliveriesCreated int       `json:"deliveries_created"`
	CreatedAt         time.Time `json:"created_at"`
}

func (h *EventHandler) IngestEvent(c *gin.Context) {
	identity, ok := AuthenticatedAPIKey(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "unauthorized",
		})
		return
	}

	var request ingestEventRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid request body",
		})
		return
	}

	result, err := h.service.IngestEvent(
		c.Request.Context(),
		&ingestion.IngestEventInput{
			TenantID:       identity.TenantID,
			EventType:      request.EventType,
			Payload:        request.Payload,
			IdempotencyKey: c.GetHeader("Idempotency-Key"),
		},
	)

	if err != nil {
		switch {
		case errors.Is(err, ingestion.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, ingestion.ErrIdempotencyConflict):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to ingest event",
			})
		}
		return
	}

	c.JSON(http.StatusAccepted, ingestEventResponse{
		EventID:           result.EventID,
		EventType:         result.EventType,
		Status:            result.Status,
		DeliveriesCreated: result.DeliveriesCreated,
		CreatedAt:         result.CreatedAt,
	})
}
