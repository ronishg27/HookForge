package webhook

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxRetryAfterDelay = time.Hour

// ParseRetryAfter parses an HTTP Retry-After header.
// The returned boolean indicates whether the header was valid.
func ParseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)

	if value == "" {
		return 0, false
	}

	// First, check for the delta-seconds format.
	if isDecimal(value) {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			// A valid but excessively large value is capped.
			return maxRetryAfterDelay, true
		}

		maxSeconds := uint64(maxRetryAfterDelay / time.Second)
		if seconds > maxSeconds {
			return maxRetryAfterDelay, true
		}

		return time.Duration(seconds) * time.Second, true
	}

	// Otherwise, attempt to parse an HTTP date.
	retryAt, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}

	delay := retryAt.Sub(now)

	if delay <= 0 {
		return 0, true
	}

	if delay > maxRetryAfterDelay {
		return maxRetryAfterDelay, true
	}

	return delay, true
}

func isDecimal(value string) bool {
	if value == "" {
		return false
	}

	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}

	return true
}
