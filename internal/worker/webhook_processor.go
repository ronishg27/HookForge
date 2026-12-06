package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/webhook"
)

type EventReader interface {
	GetByID(
		ctx context.Context,
		tenantID uuid.UUID,
		eventID uuid.UUID,
	) (*event.Event, error)
}

type EndpointReader interface {
	GetByID(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
	) (*endpoint.WebhookEndpoint, error)

	GetSigningSecret(
		ctx context.Context,
		tenantID uuid.UUID,
		endpointID uuid.UUID,
	) (string, error)
}

type DeliveryExecutionRepository interface {
	StartAttempt(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
	) (*delivery.DeliveryAttempt, error)

	CompleteAttempt(
		ctx context.Context,
		attemptID uuid.UUID,
		result delivery.AttemptResult,
	) error

	MarkDelivered(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		completedAt time.Time,
	) error

	MarkFailed(
		ctx context.Context,
		deliveryID uuid.UUID,
		leaseToken uuid.UUID,
		completedAt time.Time,
	) error
}

type WebhookSender interface {
	Send(
		ctx context.Context,
		input webhook.DeliveryRequest,
	) (*webhook.HTTPResult, error)
}

type WebhookDeliveryProcessor struct {
	events     EventReader
	endpoints  EndpointReader
	deliveries DeliveryExecutionRepository
	client     WebhookSender
}

func NewWebhookDeliveryProcessor(
	events EventReader,
	endpoints EndpointReader,
	deliveries DeliveryExecutionRepository,
	client WebhookSender,
) (*WebhookDeliveryProcessor, error) {
	if events == nil {
		return nil, fmt.Errorf("event repository is required")
	}

	if endpoints == nil {
		return nil, fmt.Errorf("endpoint service is required")
	}

	if deliveries == nil {
		return nil, fmt.Errorf("delivery repository is required")
	}

	if client == nil {
		return nil, fmt.Errorf("webhook client is required")
	}

	return &WebhookDeliveryProcessor{
		events:     events,
		endpoints:  endpoints,
		deliveries: deliveries,
		client:     client,
	}, nil
}

func (p *WebhookDeliveryProcessor) Process(
	ctx context.Context,
	d delivery.Delivery,
) error {
	if d.ID == uuid.Nil ||
		d.TenantID == uuid.Nil ||
		d.EventID == uuid.Nil ||
		d.EndpointID == uuid.Nil ||
		d.LeaseToken == nil ||
		*d.LeaseToken == uuid.Nil {
		return fmt.Errorf("delivery is missing required identifiers or lease token")
	}

	if d.Status != delivery.StatusProcessing {
		return fmt.Errorf("delivery must be in processing state")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// 1. Load the original event.
	eventRecord, err := p.events.GetByID(
		ctx,
		d.TenantID,
		d.EventID,
	)
	if err != nil {
		return fmt.Errorf("load event: %w", err)
	}

	if eventRecord == nil {
		return fmt.Errorf("event repository returned nil event")
	}

	// 2. Load the destination endpoint.
	endpointRecord, err := p.endpoints.GetByID(
		ctx,
		d.TenantID,
		d.EndpointID,
	)
	if err != nil {
		return fmt.Errorf("load endpoint: %w", err)
	}

	if endpointRecord == nil {
		return fmt.Errorf("endpoint service returned nil endpoint")
	}

	// A previously queued delivery must not go to an endpoint
	// that has since been deactivated.
	if !endpointRecord.IsActive {
		if err := p.deliveries.MarkFailed(
			ctx,
			d.ID,
			*d.LeaseToken,
			time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("mark inactive endpoint delivery as failed: %w", err)
		}

		return nil
	}

	// 3. Retrieve and decrypt the signing secret.
	signingSecret, err := p.endpoints.GetSigningSecret(
		ctx,
		d.TenantID,
		d.EndpointID,
	)
	if err != nil {
		return fmt.Errorf("retrieve endpoint signing secret: %w", err)
	}

	if signingSecret == "" {
		return fmt.Errorf("endpoint signing secret is empty")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// 4. Start the attempt. This atomically increments attempt_count
	// and creates its delivery_attempts record.
	attempt, err := p.deliveries.StartAttempt(
		ctx,
		d.ID,
		*d.LeaseToken,
	)
	if err != nil {
		return fmt.Errorf("start delivery attempt: %w", err)
	}

	if attempt == nil {
		return fmt.Errorf("delivery repository returned nil attempt")
	}

	// 5. Execute the signed HTTP request.
	httpResult, sendErr := p.client.Send(
		ctx,
		webhook.DeliveryRequest{
			EndpointURL: endpointRecord.URL,
			EventID:     eventRecord.ID,
			DeliveryID:  d.ID,
			EventType:   eventRecord.EventType,
			CreatedAt:   eventRecord.CreatedAt,
			Payload:     eventRecord.Payload,
			Secret:      []byte(signingSecret),
		},
	)

	// 6. Convert the HTTP result into our persistent attempt model.
	attemptResult := delivery.AttemptResult{
		CompletedAt: time.Now().UTC(),
	}

	if httpResult != nil {
		attemptResult.ResponseStatus = httpResult.ResponseStatus
		attemptResult.ResponseBody = httpResult.ResponseBody
		attemptResult.DurationMS = httpResult.DurationMS
	}

	if sendErr != nil {
		message := sendErr.Error()
		attemptResult.ErrorMessage = &message
	}

	if httpResult == nil && sendErr == nil {
		message := "webhook client returned no result"
		attemptResult.ErrorMessage = &message
	}

	// 7. Persist the outcome even when HTTP execution failed.
	completeErr := p.deliveries.CompleteAttempt(
		ctx,
		attempt.ID,
		attemptResult,
	)
	if completeErr != nil {
		if sendErr != nil {
			return fmt.Errorf(
				"complete delivery attempt after HTTP error (%v): %w",
				sendErr,
				completeErr,
			)
		}

		return fmt.Errorf("complete delivery attempt: %w", completeErr)
	}

	if sendErr != nil {
		return fmt.Errorf("execute webhook: %w", sendErr)
	}

	if httpResult == nil || httpResult.ResponseStatus == nil {
		return fmt.Errorf("webhook execution returned no HTTP response status")
	}

	// 8. Mark successful HTTP responses as delivered.
	if webhook.ClassifyHTTPStatus(*httpResult.ResponseStatus) != webhook.OutcomeSucceeded {
		return fmt.Errorf(
			"webhook endpoint returned HTTP status %d",
			*httpResult.ResponseStatus,
		)
	}

	if err := p.deliveries.MarkDelivered(
		ctx,
		d.ID,
		*d.LeaseToken,
		time.Now().UTC(),
	); err != nil {
		return fmt.Errorf("mark delivery as delivered: %w", err)
	}

	return nil
}
