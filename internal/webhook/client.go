package webhook

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
)

const userAgent = "HookForge/1.0"

type DeliveryRequest struct {
	EndpointURL string
	EventID     uuid.UUID
	DeliveryID  uuid.UUID
	EventType   string
	CreatedAt   time.Time
	Payload     []byte
	Secret      []byte
}

func BuildHTTPRequest(
	ctx context.Context,
	input DeliveryRequest,
	timestamp int64,
) (*http.Request, error) {
	if input.EventID == uuid.Nil || input.DeliveryID == uuid.Nil {
		return nil, fmt.Errorf("event ID and delivery ID are required")
	}

	if input.EventType == "" {
		return nil, fmt.Errorf("event type is required")
	}

	if input.CreatedAt.IsZero() {
		return nil, fmt.Errorf("event creation time is required")
	}

	if len(input.Secret) == 0 {
		return nil, fmt.Errorf("signing secret is required")
	}

	if !httpURLAllowed(input.EndpointURL) {
		return nil, fmt.Errorf("invalid webhook endpoint URL")
	}

	body, err := BuildPayload(
		input.EventID,
		input.EventType,
		input.CreatedAt,
		input.Payload,
	)
	if err != nil {
		return nil, err
	}

	signature, err := SignPayload(input.Secret, timestamp, body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		input.EndpointURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create webhook request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-HookForge-Event-ID", input.EventID.String())
	req.Header.Set("X-HookForge-Delivery-ID", input.DeliveryID.String())
	req.Header.Set("X-HookForge-Event-Type", input.EventType)
	req.Header.Set("X-HookForge-Timestamp", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-HookForge-Signature", signature)

	return req, nil
}

func httpURLAllowed(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	return (parsed.Scheme == "http" || parsed.Scheme == "https") &&
		parsed.Hostname() != "" &&
		parsed.User == nil &&
		parsed.Fragment == ""
}
