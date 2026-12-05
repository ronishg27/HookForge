package webhook

import (
	"testing"
	"time"
)

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name          string
		value         string
		expectedDelay time.Duration
		expectedValid bool
	}{
		{
			name:          "DeltaSeconds",
			value:         "30",
			expectedDelay: 30 * time.Second,
			expectedValid: true,
		},
		{
			name:          "ZeroSeconds",
			value:         "0",
			expectedDelay: 0,
			expectedValid: true,
		},
		{
			name:          "Whitespace",
			value:         "  45  ",
			expectedDelay: 45 * time.Second,
			expectedValid: true,
		},
		{
			name:          "HTTPDate",
			value:         "Sat, 05 Dec 2026 10:05:00 GMT",
			expectedDelay: 5 * time.Minute,
			expectedValid: true,
		},
		{
			name:          "PastHTTPDate",
			value:         "Sat, 05 Dec 2026 09:55:00 GMT",
			expectedDelay: 0,
			expectedValid: true,
		},
		{
			name:          "ExceedsMaximum",
			value:         "7200",
			expectedDelay: time.Hour,
			expectedValid: true,
		},
		{
			name:          "LargeInteger",
			value:         "999999999999999999999999999999",
			expectedDelay: time.Hour,
			expectedValid: true,
		},
		{
			name:          "Empty",
			value:         "",
			expectedValid: false,
		},
		{
			name:          "Negative",
			value:         "-10",
			expectedValid: false,
		},
		{
			name:          "Decimal",
			value:         "10.5",
			expectedValid: false,
		},
		{
			name:          "InvalidDate",
			value:         "not-a-date",
			expectedValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, valid := ParseRetryAfter(tt.value, now)

			if valid != tt.expectedValid {
				t.Fatalf("expected valid=%v, got %v", tt.expectedValid, valid)
			}

			if got != tt.expectedDelay {
				t.Errorf("expected delay %v, got %v", tt.expectedDelay, got)
			}
		})
	}
}
