package webhook

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"testing"
)

func TestClassifyTransportError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected DeliveryOutcome
	}{
		{
			name:     "NoError",
			err:      nil,
			expected: OutcomeSucceeded,
		},
		{
			name: "ConnectionRefused",
			err: &net.OpError{
				Op:  "dial",
				Net: "tcp",
				Err: errors.New("connection refused"),
			},
			expected: OutcomeRetryable,
		},
		{
			name: "DNSFailure",
			err: &net.DNSError{
				Err:  "no such host",
				Name: "example.com",
			},
			expected: OutcomeRetryable,
		},
		{
			name: "RequestTimeout",
			err: &url.Error{
				Op:  "Post",
				URL: "https://example.com/webhook",
				Err: context.DeadlineExceeded,
			},
			expected: OutcomeRetryable,
		},
		{
			name:     "GenericNetworkError",
			err:      errors.New("temporary network failure"),
			expected: OutcomeRetryable,
		},
		{
			name: "CertificateHostnameMismatch",
			err: x509.HostnameError{
				Certificate: &x509.Certificate{},
				Host:        "example.com",
			},
			expected: OutcomePermanent,
		},
		{
			name: "UnknownCertificateAuthority",
			err: x509.UnknownAuthorityError{
				Cert: &x509.Certificate{},
			},
			expected: OutcomePermanent,
		},
		{
			name: "InvalidCertificate",
			err: x509.CertificateInvalidError{
				Cert:   &x509.Certificate{},
				Reason: x509.Expired,
			},
			expected: OutcomePermanent,
		},
		{
			name:     "DestinationRejected",
			err:      fmt.Errorf("dial failed: %w", ErrDestinationRejected),
			expected: OutcomePermanent,
		},
		{
			name:     "InvalidWebhookRequest",
			err:      fmt.Errorf("request failed: %w", ErrInvalidWebhookRequest),
			expected: OutcomePermanent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyTransportError(tt.err)

			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
