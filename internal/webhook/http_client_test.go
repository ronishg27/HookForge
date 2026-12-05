package webhook

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestHTTPClient(server *httptest.Server) *Client {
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

func newTestDeliveryRequest(serverURL string) DeliveryRequest {
	return DeliveryRequest{
		EndpointURL: serverURL,
		EventID:     uuid.New(),
		DeliveryID:  uuid.New(),
		EventType:   "order.created",
		CreatedAt:   time.Now().UTC(),
		Payload:     []byte(`{"order_id":"order-123"}`),
		Secret:      []byte("test-secret"),
	}
}

func TestClient_Send(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("unexpected content type: %s", got)
		}

		if got := r.Header.Get("X-HookForge-Event-Type"); got != "order.created" {
			t.Errorf("unexpected event type: %s", got)
		}

		if got := r.Header.Get("X-HookForge-Signature"); !strings.HasPrefix(got, "v1=") {
			t.Errorf("invalid signature header: %s", got)
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"received":true}`))
	}))
	defer server.Close()

	client := newTestHTTPClient(server)

	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(server.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if result.ResponseStatus == nil || *result.ResponseStatus != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %v", result.ResponseStatus)
	}

	if result.ResponseBody == nil || *result.ResponseBody != `{"received":true}` {
		t.Errorf("unexpected response body: %v", result.ResponseBody)
	}

	if result.DurationMS < 0 {
		t.Errorf("expected non-negative duration, got %d", result.DurationMS)
	}

	if result.ResponseTruncated {
		t.Error("expected response not to be truncated")
	}
}

func TestClient_Send_DoesNotFollowRedirects(t *testing.T) {
	var destinationCalls int

	destination := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		destinationCalls++
		w.WriteHeader(http.StatusOK)
	}))
	defer destination.Close()

	source := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	defer source.Close()

	client := newTestHTTPClient(source)

	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(source.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if result.ResponseStatus == nil || *result.ResponseStatus != http.StatusFound {
		t.Errorf("expected HTTP 302, got %v", result.ResponseStatus)
	}

	if destinationCalls != 0 {
		t.Errorf("expected redirect destination not to be called, got %d calls", destinationCalls)
	}
}

func TestClient_Send_TruncatesLargeResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBodySize+1024)))
	}))
	defer server.Close()

	client := newTestHTTPClient(server)

	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(server.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if !result.ResponseTruncated {
		t.Error("expected response to be marked as truncated")
	}

	if result.ResponseBody == nil {
		t.Fatal("expected response body")
	}

	if len(*result.ResponseBody) > maxResponseBodySize {
		t.Errorf("response body exceeds limit: %d bytes", len(*result.ResponseBody))
	}
}

func TestClient_Send_NetworkError(t *testing.T) {
	transport := &http.Transport{
		DialContext: func(
			context.Context,
			string,
			string,
		) (net.Conn, error) {
			return nil, fmt.Errorf("connection refused")
		},
	}

	client := newClientWithTransport(transport)

	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest("http://example.com/webhook"),
	)

	if err == nil {
		t.Fatal("expected network error")
	}

	if result == nil {
		t.Fatal("expected result containing execution duration")
	}

	if result.ResponseStatus != nil {
		t.Errorf("expected nil response status, got %d", *result.ResponseStatus)
	}
}

func TestClient_Send_ParsesRetryAfterSeconds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	client := newTestHTTPClient(server)
	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(server.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if result.RetryAfter == nil {
		t.Fatal("expected Retry-After duration")
	}

	if *result.RetryAfter <= 0 || *result.RetryAfter > 30*time.Second {
		t.Errorf("unexpected Retry-After duration: %v", *result.RetryAfter)
	}
}

func TestClient_Send_ParsesRetryAfterHTTPDate(t *testing.T) {
	requestedTime := time.Now().UTC().Add(2 * time.Minute)

	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Retry-After", requestedTime.Format(http.TimeFormat))
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := newTestHTTPClient(server)
	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(server.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if result.RetryAfter == nil {
		t.Fatal("expected Retry-After duration")
	}

	if *result.RetryAfter <= time.Minute || *result.RetryAfter > 2*time.Minute {
		t.Errorf("unexpected Retry-After duration: %v", *result.RetryAfter)
	}
}

func TestClient_Send_IgnoresInvalidRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Retry-After", "invalid-value")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	client := newTestHTTPClient(server)
	result, err := client.Send(
		context.Background(),
		newTestDeliveryRequest(server.URL),
	)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}

	if result.RetryAfter != nil {
		t.Errorf("expected nil Retry-After, got %v", *result.RetryAfter)
	}
}
