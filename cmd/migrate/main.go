package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
	"github.com/ronishg27/HookForge/internal/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migration command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load environment: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	migration, err := migrate.New(
		"file://migrations",
		cfg.DatabaseURL,
	)

	if err != nil {
		return fmt.Errorf("initialize migrations: %w", err)
	}

	defer migration.Close()

	direction := "up"
	if len(os.Args) > 1 {
		direction = os.Args[1]
	}

	switch direction {
	case "up":
		err = migration.Up()
	case "down":
		err = migration.Steps(-1)

	default:
		return fmt.Errorf("invalid migration direction: %s", direction)
	}

	if errors.Is(err, migrate.ErrNoChange) {
		slog.Info("database is already up to date")
		return nil
	}
	if err != nil {
		return fmt.Errorf("run %s migration: %w", direction, err)
	}

	slog.Info("database migration completed", "direction", direction)
	return nil
}
