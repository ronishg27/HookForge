package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/ronishg27/HookForge/internal/config"
	"github.com/ronishg27/HookForge/internal/database"
)

func main() {
	if err := run(); err != nil {
		slog.Error("HookForge exited with error", "error", err)
		os.Exit(1)
	}

}

func run() error {
	if err := loadLocalEnv(); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	pool, err := database.NewPool(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}

	defer pool.Close()

	logger.Info(
		"starting HookForge",
		"environment", cfg.AppEnv,
		"port", cfg.AppPort,
		"worker_count", cfg.WorkerCount,
	)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	<-ctx.Done()

	logger.Info("shutdown signal received")
	logger.Info("HookForge stopped")

	return nil
}

func newLogger(level string) *slog.Logger {
	var logLevel slog.Level
	switch level {
	case "debug":
		logLevel = slog.LevelDebug
	case "info":
		logLevel = slog.LevelInfo
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError

	}

	return slog.New(slog.NewTextHandler(
		os.Stdout,
		&slog.HandlerOptions{Level: logLevel},
	))
}

func loadLocalEnv() error {
	appEnv := os.Getenv("APP_ENV")

	// Do not load local .env files in production or test environments.
	if appEnv != "" && appEnv != "development" {
		return nil
	}

	if err := godotenv.Load(); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("load .env file: %w", err)
		}
	}

	return nil
}
