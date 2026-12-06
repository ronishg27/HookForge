package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/config"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/secret"
	"github.com/ronishg27/HookForge/internal/webhook"
	"github.com/ronishg27/HookForge/internal/worker"
)

type App struct {
	db              *pgxpool.Pool
	runtime         *worker.Runtime
	endpointService *endpoint.Service
	eventRepo       event.Repository
	deliveryRepo    delivery.Repository
	processor       worker.DeliveryProcessor
}

func New(
	ctx context.Context,
	cfg config.Config,
) (*App, error) {

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("initialize database: %w", err)
	}

	// closing pool on errors, and leave it open on success
	keepPool := false
	defer func() {
		if !keepPool {
			pool.Close()
		}
	}()

	manager, err := secret.NewManager(cfg.WebhookEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("initialize webhook secret manager: %w", err)
	}

	endpointRepo := endpoint.NewPostgresRepository(pool)
	endpointService := endpoint.NewService(endpointRepo, manager)
	eventRepo := event.NewPostgresRepository(pool)
	deliveryRepo := delivery.NewPostgresRepository(pool)

	webhookClient, err := webhook.NewClientWithTimeout(cfg.DeliveryHTTPTimeout)
	if err != nil {
		return nil, fmt.Errorf("initialize webhook client: %w", err)
	}

	retryPolicy, err := worker.NewRetryPolicy(
		cfg.MaxDeliveryAttempts,
		cfg.RetryInitialDelay,
		cfg.RetryMaxDelay,
	)

	processor, err := worker.NewWebhookDeliveryProcessor(
		eventRepo,
		endpointService,
		deliveryRepo,
		webhookClient,
		retryPolicy,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize webhook processor: %w", err)
	}

	runtime, err := worker.NewRuntime(
		deliveryRepo,
		processor,
		worker.RuntimeConfig{
			WorkerCount:            cfg.WorkerCount,
			ChannelCapacity:        cfg.WorkerChannelCapacity,
			LeaseDuration:          cfg.DeliveryLeaseDuration,
			LeaseRenewalInterval:   cfg.LeaseRenewalInterval,
			DispatcherPollInterval: cfg.DispatcherPollInterval,
			RecoveryBatchSize:      cfg.RecoveryBatchSize,
			RecoveryPollInterval:   cfg.RecoveryPollInterval,
			ShutdownGracePeriod:    cfg.ShutdownGracePeriod,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("initialize worker runtime: %w", err)
	}

	keepPool = true
	return &App{
		db:              pool,
		endpointService: endpointService,
		eventRepo:       eventRepo,
		deliveryRepo:    deliveryRepo,
		processor:       processor,
		runtime:         runtime,
	}, nil

}

func (a *App) Run(ctx context.Context) error {
	return a.runtime.Run(ctx)
}

func (a *App) Close() {
	if a == nil || a.db == nil {
		return
	}

	a.db.Close()
}
