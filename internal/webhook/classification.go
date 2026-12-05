package webhook

type DeliveryOutcome string

const (
	OutcomeSucceeded DeliveryOutcome = "succeeded"
	OutcomeRetryable DeliveryOutcome = "retryable"
	OutcomePermanent DeliveryOutcome = "permanent"
)

func ClassifyHTTPStatus(status int) DeliveryOutcome {
	switch {
	case status >= 200 && status < 300:
		return OutcomeSucceeded

	case status == 408 || status == 425 || status == 429:
		return OutcomeRetryable

	case status >= 500 && status <= 599:
		return OutcomeRetryable

	default:
		return OutcomePermanent
	}
}
