package app

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ronishg27/HookForge/internal/apikey"
	"github.com/ronishg27/HookForge/internal/config"
	"github.com/ronishg27/HookForge/internal/database"
	"github.com/ronishg27/HookForge/internal/delivery"
	"github.com/ronishg27/HookForge/internal/endpoint"
	"github.com/ronishg27/HookForge/internal/event"
	"github.com/ronishg27/HookForge/internal/ingestion"
	"github.com/ronishg27/HookForge/internal/secret"
	httptransport "github.com/ronishg27/HookForge/internal/transport/http"
	"github.com/ronishg27/HookForge/internal/webhook"
	"github.com/ronishg27/HookForge/internal/worker"
	"golang.org/x/sync/errgroup"
)

type App struct {
	db                  *pgxpool.Pool
	runtime             *worker.Runtime
	endpointService     *endpoint.Service
	eventRepo           event.Repository
	deliveryRepo        delivery.Repository
	processor           worker.DeliveryProcessor
	apiKeyService       *apikey.Service
	ingestionService    *ingestion.Service
	httpServer          *httptransport.Server
	shutdownGracePeriod time.Duration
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
	subscriptionRepo := endpoint.NewPostgresSubscriptionRepository(pool, pool)
	subscriptionService := endpoint.NewSubscriptionService(endpointRepo, subscriptionRepo)
	eventRepo := event.NewPostgresRepository(pool)
	deliveryRepo := delivery.NewPostgresRepository(pool, pool)
	deliveryService := delivery.NewService(deliveryRepo, endpointService)

	apiKeyRepo := apikey.NewPostgresRepository(pool)
	apiKeyService := apikey.NewService(apiKeyRepo)

	ingestionUow := ingestion.NewPostgresUnitOfWork(pool)
	ingestionService := ingestion.NewService(ingestionUow)

	router := httptransport.NewRouter(httptransport.RouterDependencies{
		Database:                pool,
		APIKeyAuthenticator:     apiKeyService,
		LastUsedUpdater:         apiKeyService,
		APIKeyManagementService: apiKeyService,
		EventIngestionService:   ingestionService,
		EndpointService:         endpointService,
		SubscriptionService:     subscriptionService,
		DeliveryService:         deliveryService,
	})
	httpServer, err := httptransport.NewServer(cfg.AppPort, router)
	if err != nil {
		return nil, fmt.Errorf("initialize http server: %w", err)
	}

	webhookClient, err := webhook.NewClientWithTimeout(cfg.DeliveryHTTPTimeout)
	if err != nil {
		return nil, fmt.Errorf("initialize webhook client: %w", err)
	}

	retryPolicy, err := worker.NewRetryPolicy(
		cfg.MaxDeliveryAttempts,
		cfg.RetryInitialDelay,
		cfg.RetryMaxDelay,
	)

	if err != nil {
		return nil, fmt.Errorf("initialize retry policy: %w", err)
	}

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
			MaxDeliveryAttempts:    cfg.MaxDeliveryAttempts,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("initialize worker runtime: %w", err)
	}

	keepPool = true
	return &App{
		db:                  pool,
		endpointService:     endpointService,
		eventRepo:           eventRepo,
		deliveryRepo:        deliveryRepo,
		processor:           processor,
		runtime:             runtime,
		apiKeyService:       apiKeyService,
		ingestionService:    ingestionService,
		httpServer:          httpServer,
		shutdownGracePeriod: cfg.ShutdownGracePeriod,
	}, nil

}

// if either server or runtime fails, both are shutdown graccefully

func (a *App) Run(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)

	group.Go(func() error {
		return a.httpServer.Run(ctx, a.shutdownGracePeriod)
	})

	group.Go(func() error {
		return a.runtime.Run(ctx)
	})

	return group.Wait()
}

func (a *App) Close() {
	if a == nil || a.db == nil {
		return
	}

	a.db.Close()
}
