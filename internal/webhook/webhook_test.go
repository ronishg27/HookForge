package webhook

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
)

// NewTestClient creates a webhook Client that sends requests to the given
// httptest.Server. It preserves all SSRF protections and other security
// features of the production client, only replacing the dialer to target
// the test server.
//
// This is intended for integration tests that need to verify webhook delivery
// behavior against a local test server.
func NewTestClient(server *httptest.Server) *Client {
	target, err := url.Parse(server.URL)
	if err != nil {
		panic(err)
	}

	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(
			ctx context.Context,
			network string,
			_ string,
		) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(
				ctx,
				network,
				target.Host,
			)
		},
	}

	return newClientWithTransport(transport)
}