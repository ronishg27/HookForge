package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                 string
	AppPort                int
	LogLevel               string
	DatabaseURL            string
	WorkerCount            int
	WorkerChannelCapacity  int
	DispatcherPollInterval time.Duration
	DeliveryLeaseDuration  time.Duration
	LeaseRenewalInterval   time.Duration
	DeliveryHTTPTimeout    time.Duration
	WebhookEncryptionKey   []byte
	RecoveryBatchSize      int
	RecoveryPollInterval   time.Duration
	ShutdownGracePeriod    time.Duration
	MaxDeliveryAttempts    int
	RetryInitialDelay      time.Duration
	RetryMaxDelay          time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:                 getEnv("APP_ENV", "development"),
		AppPort:                8080,
		LogLevel:               strings.ToLower(getEnv("LOG_LEVEL", "debug")),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),
		WorkerCount:            5,
		WorkerChannelCapacity:  20,
		DispatcherPollInterval: time.Second,
		DeliveryLeaseDuration:  30 * time.Second,
		LeaseRenewalInterval:   10 * time.Second,
		DeliveryHTTPTimeout:    10 * time.Second,
		RecoveryBatchSize:      100,
		RecoveryPollInterval:   5 * time.Second,
		ShutdownGracePeriod:    30 * time.Second,
		MaxDeliveryAttempts:    8,
		RetryInitialDelay:      5 * time.Second,
		RetryMaxDelay:          time.Hour,
	}

	encryptionKey := strings.TrimSpace(os.Getenv("WEBHOOK_ENCRYPTION_KEY"))

	if encryptionKey != "" {
		key, err := base64.StdEncoding.Strict().DecodeString(encryptionKey)
		if err != nil {
			return Config{}, fmt.Errorf("WEBHOOK_ENCRYPTION_KEY must be valid Base64")
		}

		if len(key) != 32 {
			return Config{}, fmt.Errorf("WEBHOOK_ENCRYPTION_KEY must decode to exactly 32 bytes")
		}

		cfg.WebhookEncryptionKey = key
	}

	var err error

	if cfg.AppPort, err = getIntEnv("APP_PORT", cfg.AppPort); err != nil {
		return Config{}, err
	}

	if cfg.WorkerCount, err = getIntEnv("WORKER_COUNT", cfg.WorkerCount); err != nil {
		return Config{}, err
	}

	if cfg.WorkerChannelCapacity, err = getIntEnv(
		"WORKER_CHANNEL_CAPACITY",
		cfg.WorkerChannelCapacity,
	); err != nil {
		return Config{}, err
	}

	if cfg.DispatcherPollInterval, err = getDurationEnv(
		"DISPATCHER_POLL_INTERVAL",
		cfg.DispatcherPollInterval,
	); err != nil {
		return Config{}, err
	}

	if cfg.DeliveryLeaseDuration, err = getDurationEnv(
		"DELIVERY_LEASE_DURATION",
		cfg.DeliveryLeaseDuration,
	); err != nil {
		return Config{}, err
	}

	if cfg.LeaseRenewalInterval, err = getDurationEnv(
		"LEASE_RENEWAL_INTERVAL",
		cfg.LeaseRenewalInterval,
	); err != nil {
		return Config{}, err
	}

	if cfg.DeliveryHTTPTimeout, err = getDurationEnv(
		"DELIVERY_HTTP_TIMEOUT",
		cfg.DeliveryHTTPTimeout,
	); err != nil {
		return Config{}, err
	}

	if cfg.MaxDeliveryAttempts, err = getIntEnv(
		"MAX_DELIVERY_ATTEMPTS",
		cfg.MaxDeliveryAttempts,
	); err != nil {
		return Config{}, err
	}

	if cfg.RetryInitialDelay, err = getDurationEnv(
		"RETRY_INITIAL_DELAY",
		cfg.RetryInitialDelay,
	); err != nil {
		return Config{}, err
	}

	if cfg.RetryMaxDelay, err = getDurationEnv(
		"RETRY_MAX_DELAY",
		cfg.RetryMaxDelay,
	); err != nil {
		return Config{}, err
	}

	if cfg.RecoveryBatchSize, err = getIntEnv(
		"RECOVERY_BATCH_SIZE",
		cfg.RecoveryBatchSize,
	); err != nil {
		return Config{}, err
	}

	if cfg.RecoveryPollInterval, err = getDurationEnv(
		"RECOVERY_POLL_INTERVAL",
		cfg.RecoveryPollInterval,
	); err != nil {
		return Config{}, err
	}

	if cfg.ShutdownGracePeriod, err = getDurationEnv(
		"SHUTDOWN_GRACE_PERIOD",
		cfg.ShutdownGracePeriod,
	); err != nil {
		return Config{}, err
	}

	if err := validate(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func getIntEnv(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid integer", key)
	}

	return parsed, nil
}

func getDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration", key)
	}

	return parsed, nil
}

func validate(cfg Config) error {
	switch cfg.AppEnv {
	case "development", "test", "production":
	default:
		return fmt.Errorf("APP_ENV must be development, test, or production")
	}

	if cfg.AppPort < 1 || cfg.AppPort > 65535 {
		return fmt.Errorf("APP_PORT must be between 1 and 65535")
	}

	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}

	if cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	if err := validateDatabaseURL(cfg.DatabaseURL); err != nil {
		return err
	}

	if cfg.WorkerCount <= 0 {
		return fmt.Errorf("WORKER_COUNT must be greater than zero")
	}

	if cfg.WorkerChannelCapacity <= 0 {
		return fmt.Errorf("WORKER_CHANNEL_CAPACITY must be greater than zero")
	}

	if cfg.DispatcherPollInterval <= 0 {
		return fmt.Errorf("DISPATCHER_POLL_INTERVAL must be positive")
	}

	if cfg.DeliveryLeaseDuration <= 0 {
		return fmt.Errorf("DELIVERY_LEASE_DURATION must be positive")
	}

	if cfg.LeaseRenewalInterval <= 0 {
		return fmt.Errorf("LEASE_RENEWAL_INTERVAL must be positive")
	}

	if cfg.LeaseRenewalInterval >= cfg.DeliveryLeaseDuration {
		return fmt.Errorf("LEASE_RENEWAL_INTERVAL must be shorter than DELIVERY_LEASE_DURATION")
	}

	if cfg.DeliveryHTTPTimeout <= 0 {
		return fmt.Errorf("DELIVERY_HTTP_TIMEOUT must be positive")
	}

	if cfg.RecoveryBatchSize <= 0 {
		return fmt.Errorf("RECOVERY_BATCH_SIZE must be greater than zero")
	}

	if cfg.RecoveryPollInterval <= 0 {
		return fmt.Errorf("RECOVERY_POLL_INTERVAL must be positive")
	}

	if cfg.ShutdownGracePeriod <= 0 {
		return fmt.Errorf("SHUTDOWN_GRACE_PERIOD must be positive")
	}

	if cfg.MaxDeliveryAttempts <= 0 {
		return fmt.Errorf("MAX_DELIVERY_ATTEMPTS must be greater than zero")
	}

	if cfg.RetryInitialDelay <= 0 {
		return fmt.Errorf("RETRY_INITIAL_DELAY must be positive")
	}

	if cfg.RetryMaxDelay <= 0 {
		return fmt.Errorf("RETRY_MAX_DELAY must be positive")
	}

	if cfg.RetryInitialDelay > cfg.RetryMaxDelay {
		return fmt.Errorf("RETRY_INITIAL_DELAY must not exceed RETRY_MAX_DELAY")
	}

	return nil
}

func validateDatabaseURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL must be a valid PostgreSQL connection URL")
	}

	if (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		parsed.Host == "" ||
		parsed.Path == "" ||
		parsed.Path == "/" {
		return fmt.Errorf("DATABASE_URL must be a PostgreSQL URL with a host and database name")
	}

	return nil
}
