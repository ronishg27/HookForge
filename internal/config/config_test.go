package config

import (
	"strings"
	"testing"
	"time"
)

func setRequiredDatabaseURL(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:password@localhost:5432/hookforge?sslmode=disable")
}

func clearConfigEnv(t *testing.T) {
	t.Helper()

	keys := []string{
		"APP_ENV",
		"APP_PORT",
		"LOG_LEVEL",
		"DATABASE_URL",
		"WORKER_COUNT",
		"WORKER_CHANNEL_CAPACITY",
		"DISPATCHER_POLL_INTERVAL",
		"DELIVERY_LEASE_DURATION",
		"LEASE_RENEWAL_INTERVAL",
		"DELIVERY_HTTP_TIMEOUT",
	}

	for _, key := range keys {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)
	setRequiredDatabaseURL(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Errorf("expected development environment, got %q", cfg.AppEnv)
	}

	if cfg.AppPort != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.AppPort)
	}

	if cfg.LogLevel != "debug" {
		t.Errorf("expected debug log level, got %q", cfg.LogLevel)
	}

	if cfg.WorkerCount != 5 {
		t.Errorf("expected 5 workers, got %d", cfg.WorkerCount)
	}

	if cfg.WorkerChannelCapacity != 20 {
		t.Errorf("expected channel capacity 20, got %d", cfg.WorkerChannelCapacity)
	}

	if cfg.DispatcherPollInterval != time.Second {
		t.Errorf("unexpected dispatcher polling interval: %v", cfg.DispatcherPollInterval)
	}

	if cfg.DeliveryLeaseDuration != 30*time.Second {
		t.Errorf("unexpected lease duration: %v", cfg.DeliveryLeaseDuration)
	}

	if cfg.LeaseRenewalInterval != 10*time.Second {
		t.Errorf("unexpected renewal interval: %v", cfg.LeaseRenewalInterval)
	}

	if cfg.DeliveryHTTPTimeout != 10*time.Second {
		t.Errorf("unexpected HTTP timeout: %v", cfg.DeliveryHTTPTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearConfigEnv(t)
	setRequiredDatabaseURL(t)

	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_PORT", "9090")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("WORKER_COUNT", "8")
	t.Setenv("WORKER_CHANNEL_CAPACITY", "40")
	t.Setenv("DISPATCHER_POLL_INTERVAL", "2s")
	t.Setenv("DELIVERY_LEASE_DURATION", "60s")
	t.Setenv("LEASE_RENEWAL_INTERVAL", "15s")
	t.Setenv("DELIVERY_HTTP_TIMEOUT", "8s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.AppPort != 9090 || cfg.WorkerCount != 8 {
		t.Errorf("environment overrides were not applied")
	}

	if cfg.DeliveryLeaseDuration != 60*time.Second {
		t.Errorf("expected 60s lease duration, got %v", cfg.DeliveryLeaseDuration)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	clearConfigEnv(t)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when DATABASE_URL is missing")
	}
}

func TestLoadInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"invalid port", "APP_PORT", "invalid"},
		{"port out of range", "APP_PORT", "70000"},
		{"invalid log level", "LOG_LEVEL", "verbose"},
		{"invalid worker count", "WORKER_COUNT", "abc"},
		{"zero worker count", "WORKER_COUNT", "0"},
		{"invalid duration", "DELIVERY_HTTP_TIMEOUT", "invalid"},
		{"zero HTTP timeout", "DELIVERY_HTTP_TIMEOUT", "0s"},
		{"invalid environment", "APP_ENV", "staging"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			setRequiredDatabaseURL(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("expected validation error for %s", tt.key)
			}
		})
	}
}

func TestLoadDoesNotExposeDatabaseURL(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("DATABASE_URL", "not-a-valid-database-url-with-secret")

	_, err := Load()
	if err == nil {
		t.Fatal("expected DATABASE_URL validation error")
	}

	if strings.Contains(err.Error(), "secret") {
		t.Fatal("error message exposed database URL contents")
	}
}
