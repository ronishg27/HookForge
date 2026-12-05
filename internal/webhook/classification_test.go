package webhook

import "testing"

func TestClassifyHTTPStatus(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		expected DeliveryOutcome
	}{
		{"OK", 200, OutcomeSucceeded},
		{"Created", 201, OutcomeSucceeded},
		{"Accepted", 202, OutcomeSucceeded},
		{"NoContent", 204, OutcomeSucceeded},

		{"MovedPermanently", 301, OutcomePermanent},
		{"Found", 302, OutcomePermanent},
		{"BadRequest", 400, OutcomePermanent},
		{"Unauthorized", 401, OutcomePermanent},
		{"Forbidden", 403, OutcomePermanent},
		{"NotFound", 404, OutcomePermanent},
		{"UnprocessableEntity", 422, OutcomePermanent},

		{"RequestTimeout", 408, OutcomeRetryable},
		{"TooEarly", 425, OutcomeRetryable},
		{"TooManyRequests", 429, OutcomeRetryable},

		{"InternalServerError", 500, OutcomeRetryable},
		{"BadGateway", 502, OutcomeRetryable},
		{"ServiceUnavailable", 503, OutcomeRetryable},
		{"GatewayTimeout", 504, OutcomeRetryable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyHTTPStatus(tt.status)

			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
