package config

import (
	"bytes"
	"encoding/base64"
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
		"WEBHOOK_ENCRYPTION_KEY",
		"RECOVERY_BATCH_SIZE",
		"RECOVERY_POLL_INTERVAL",
		"SHUTDOWN_GRACE_PERIOD",
		"MAX_DELIVERY_ATTEMPTS",
		"RETRY_INITIAL_DELAY",
		"RETRY_MAX_DELAY",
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

	if cfg.RecoveryBatchSize != 100 {
		t.Errorf("expected recovery batch size 100, got %d", cfg.RecoveryBatchSize)
	}

	if cfg.RecoveryPollInterval != 5*time.Second {
		t.Errorf("expected recovery interval 5s, got %v", cfg.RecoveryPollInterval)
	}

	if cfg.ShutdownGracePeriod != 30*time.Second {
		t.Errorf("expected shutdown grace period 30s, got %v", cfg.ShutdownGracePeriod)
	}

	if cfg.MaxDeliveryAttempts != 8 {
		t.Errorf("expected 8 maximum delivery attempts, got %d", cfg.MaxDeliveryAttempts)
	}

	if cfg.RetryInitialDelay != 5*time.Second {
		t.Errorf("expected initial retry delay 5s, got %v", cfg.RetryInitialDelay)
	}

	if cfg.RetryMaxDelay != time.Hour {
		t.Errorf("expected maximum retry delay 1h, got %v", cfg.RetryMaxDelay)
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
	t.Setenv("RECOVERY_BATCH_SIZE", "50")
	t.Setenv("RECOVERY_POLL_INTERVAL", "10s")
	t.Setenv("SHUTDOWN_GRACE_PERIOD", "45s")
	t.Setenv("MAX_DELIVERY_ATTEMPTS", "12")
	t.Setenv("RETRY_INITIAL_DELAY", "3s")
	t.Setenv("RETRY_MAX_DELAY", "30m")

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
	if cfg.RecoveryBatchSize != 50 {
		t.Errorf("expected recovery batch size 50, got %d", cfg.RecoveryBatchSize)
	}

	if cfg.RecoveryPollInterval != 10*time.Second {
		t.Errorf("expected recovery interval 10s, got %v", cfg.RecoveryPollInterval)
	}

	if cfg.ShutdownGracePeriod != 45*time.Second {
		t.Errorf("expected shutdown grace period 45s, got %v", cfg.ShutdownGracePeriod)
	}

	if cfg.MaxDeliveryAttempts != 12 {
		t.Errorf("expected 12 maximum attempts, got %d", cfg.MaxDeliveryAttempts)
	}

	if cfg.RetryInitialDelay != 3*time.Second {
		t.Errorf("expected initial retry delay 3s, got %v", cfg.RetryInitialDelay)
	}

	if cfg.RetryMaxDelay != 30*time.Minute {
		t.Errorf("expected maximum retry delay 30m, got %v", cfg.RetryMaxDelay)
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
		{"invalid encryption key encoding", "WEBHOOK_ENCRYPTION_KEY", "not-base64"},
		{"incorrect encryption key length", "WEBHOOK_ENCRYPTION_KEY", "YQ=="},
		{"zero recovery batch", "RECOVERY_BATCH_SIZE", "0"},
		{"invalid recovery interval", "RECOVERY_POLL_INTERVAL", "invalid"},
		{"zero recovery interval", "RECOVERY_POLL_INTERVAL", "0s"},
		{"zero shutdown grace period", "SHUTDOWN_GRACE_PERIOD", "0s"},
		{"invalid maximum attempts", "MAX_DELIVERY_ATTEMPTS", "abc"},
		{"zero maximum attempts", "MAX_DELIVERY_ATTEMPTS", "0"},
		{"invalid initial retry delay", "RETRY_INITIAL_DELAY", "invalid"},
		{"zero initial retry delay", "RETRY_INITIAL_DELAY", "0s"},
		{"invalid maximum retry delay", "RETRY_MAX_DELAY", "invalid"},
		{"zero maximum retry delay", "RETRY_MAX_DELAY", "0s"},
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

func TestLoadWebhookEncryptionKey(t *testing.T) {
	clearConfigEnv(t)
	setRequiredDatabaseURL(t)

	masterKey := bytes.Repeat([]byte{0x42}, 32)
	encodedKey := base64.StdEncoding.EncodeToString(masterKey)

	t.Setenv("WEBHOOK_ENCRYPTION_KEY", encodedKey)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if !bytes.Equal(cfg.WebhookEncryptionKey, masterKey) {
		t.Fatal("decoded encryption key does not match original")
	}
}

func TestLoadMissingWebhookEncryptionKey(t *testing.T) {
	clearConfigEnv(t)
	setRequiredDatabaseURL(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if len(cfg.WebhookEncryptionKey) != 0 {
		t.Error("expected encryption key to be empty when not configured")
	}
}

func TestLoadRetryInitialDelayExceedsMaxDelay(t *testing.T) {
	clearConfigEnv(t)
	setRequiredDatabaseURL(t)

	t.Setenv("RETRY_INITIAL_DELAY", "10m")
	t.Setenv("RETRY_MAX_DELAY", "5m")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when initial retry delay exceeds maximum retry delay")
	}
}
