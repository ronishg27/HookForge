package main

//usage:
// go run ./cmd/provision -tenant "HookForge" -key "Initial Admin Key"

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/ronishg27/HookForge/internal/config"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/provisioning"
)

func main() {
	if err := run(); err != nil {
		slog.Error("provisioning command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	tenantName := flag.String("tenant", "", "Name of the tenant to create")
	keyName := flag.String("key", "Initial API Key", "Name of the initial API key")
	flag.Parse()

	if strings.TrimSpace(*tenantName) == "" {
		return fmt.Errorf("tenant name is required; use -tenant")
	}

	if strings.TrimSpace(*keyName) == "" {
		return fmt.Errorf("API key name cannot be empty")
	}

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load environment: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	provisioner := provisioning.NewService(
		provisioning.NewPostgresTransactionBeginner(pool),
		provisioning.PostgresRepositoryFactory{},
	)

	result, err := provisioner.Provision(
		ctx,
		*tenantName,
		*keyName,
	)
	if err != nil {
		return fmt.Errorf("provision tenant: %w", err)
	}

	fmt.Println("Tenant provisioned successfully.")
	fmt.Printf("Tenant ID: %s\n", result.Tenant.ID)
	fmt.Printf("API Key ID: %s\n", result.APIKey.ID)
	fmt.Printf("API Key: %s\n", result.RawKey)
	fmt.Println("Store this API key securely. It will not be shown again.")
	return nil
}
