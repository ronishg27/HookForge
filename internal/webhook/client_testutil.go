package webhook

import (
	"net/http"
)

// NewClientWithTransportForTest creates a webhook Client with a custom HTTP
// transport. This is intended for integration tests that need to direct
// webhook requests to a test server while preserving all other client
// behavior (timeouts, redirect policy, response limits, etc.).
func NewClientWithTransportForTest(transport *http.Transport) *Client {
	return newClientWithTransport(transport)
}