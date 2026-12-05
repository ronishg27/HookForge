package webhook

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	deliveryHTTPTimeout = 10 * time.Second
	maxResponseBodySize = 64 * 1024
)

type HTTPResult struct {
	ResponseStatus    *int
	ResponseBody      *string
	DurationMS        int64
	ResponseTruncated bool
	RetryAfter        *time.Duration
}

type Client struct {
	client *http.Client
}

func NewClient() *Client {
	dialer := newSafeDialer()

	transport := &http.Transport{
		Proxy:       nil,
		DialContext: dialer.DialContext,

		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},

		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: deliveryHTTPTimeout,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       90 * time.Second,

		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 5,
		MaxConnsPerHost:     10,
	}

	return newClientWithTransport(transport)
}

func newClientWithTransport(transport *http.Transport) *Client {
	return &Client{
		client: &http.Client{
			Transport: transport,
			Timeout:   deliveryHTTPTimeout,
			CheckRedirect: func(
				req *http.Request,
				via []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Send(
	ctx context.Context,
	input DeliveryRequest,
) (*HTTPResult, error) {
	startedAt := time.Now()

	req, err := BuildHTTPRequest(
		ctx,
		input,
		startedAt.Unix(),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidWebhookRequest, err)
	}

	response, requestErr := c.client.Do(req)

	result := &HTTPResult{
		DurationMS: time.Since(startedAt).Milliseconds(),
	}

	if response != nil {
		defer response.Body.Close()

		if delay, valid := ParseRetryAfter(
			response.Header.Get("Retry-After"),
			time.Now(),
		); valid {
			result.RetryAfter = &delay
		}

		status := response.StatusCode
		result.ResponseStatus = &status

		body, err := io.ReadAll(
			io.LimitReader(response.Body, maxResponseBodySize+1),
		)
		if err != nil {
			return result, fmt.Errorf("read webhook response: %w", err)
		}

		if int64(len(body)) > maxResponseBodySize {
			body = body[:maxResponseBodySize]
			result.ResponseTruncated = true
		}

		bodyText := string(bytes.ToValidUTF8(body, []byte("?")))
		result.ResponseBody = &bodyText
	}

	if requestErr != nil {
		return result, fmt.Errorf("execute webhook request: %w", requestErr)
	}

	return result, nil
}
