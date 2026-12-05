package webhook

import (
	"crypto/x509"
	"errors"
)

func ClassifyTransportError(err error) DeliveryOutcome {
	if err == nil {
		return OutcomeSucceeded
	}

	// These errors indicate a permanent configuration or security problem.
	if errors.Is(err, ErrDestinationRejected) ||
		errors.Is(err, ErrInvalidWebhookRequest) {
		return OutcomePermanent
	}

	// Certificate validation failures are not normally resolved by retrying.
	var hostnameError x509.HostnameError
	var authorityError x509.UnknownAuthorityError
	var certificateError x509.CertificateInvalidError

	if errors.As(err, &hostnameError) ||
		errors.As(err, &authorityError) ||
		errors.As(err, &certificateError) {
		return OutcomePermanent
	}

	// Other transport failures are retryable.
	// This includes DNS failures, connection errors and timeouts.
	return OutcomeRetryable
}
