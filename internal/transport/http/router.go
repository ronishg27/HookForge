package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronishg27/HookForge/internal/apikey"
)

type DatabaseHealthChecker interface {
	Ping(ctx context.Context) error
}

type RouterDependencies struct {
	Database                DatabaseHealthChecker
	APIKeyAuthenticator     APIKeyAuthenticator
	LastUsedUpdater         APIKeyLastUsedUpdater
	EventIngestionService   EventIngestionService
	APIKeyManagementService APIKeyManagementService
	EndpointService         EndpointService
	SubscriptionService     SubscriptionService
	DeliveryService         DeliveryService
}

func NewRouter(deps RouterDependencies) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	router.GET("/ready", func(c *gin.Context) {
		if deps.Database == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
			return
		}

		if err := deps.Database.Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "not ready",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "ready",
		})
	})

	eventHandler := NewEventHandler(deps.EventIngestionService)
	apiKeyHandler := NewAPIKeyHandler(deps.APIKeyManagementService)
	endpointHandler := NewEndpointHandler(deps.EndpointService)
	subscriptionHandler := NewSubscriptionHandler(deps.SubscriptionService)
	deliveryHandler := NewDeliveryHandler(deps.DeliveryService)

	api := router.Group("/api/v1")
	api.Use(APIKeyAuth(
		deps.APIKeyAuthenticator,
		deps.LastUsedUpdater,
	))

	api.POST("/events", RequirePermission(apikey.PermissionEventsWrite), eventHandler.IngestEvent)

	api.POST("/api-keys", RequirePermission(apikey.PermissionAPIKeysWrite), apiKeyHandler.Create)
	api.GET("/api-keys", RequirePermission(apikey.PermissionAPIKeysRead), apiKeyHandler.List)
	api.DELETE("/api-keys/:id", RequirePermission(apikey.PermissionAPIKeysWrite), apiKeyHandler.Revoke)

	api.POST("/endpoints", RequirePermission(apikey.PermissionEndpointsWrite), endpointHandler.Create)
	api.GET("/endpoints", RequirePermission(apikey.PermissionEndpointsRead), endpointHandler.List)
	api.GET("/endpoints/:id/deliveries", RequirePermission(apikey.PermissionDeliveriesRead), deliveryHandler.ListByEndpoint)
	api.GET("/endpoints/:id", RequirePermission(apikey.PermissionEndpointsRead), endpointHandler.Get)
	api.PATCH("/endpoints/:id", RequirePermission(apikey.PermissionEndpointsWrite), endpointHandler.Update)
	api.DELETE("/endpoints/:id", RequirePermission(apikey.PermissionEndpointsWrite), endpointHandler.Deactivate)

	api.GET("/deliveries", RequirePermission(apikey.PermissionDeliveriesRead), deliveryHandler.List)
	api.GET("/deliveries/:id", RequirePermission(apikey.PermissionDeliveriesRead), deliveryHandler.Get)
	api.GET("/deliveries/:id/attempts", RequirePermission(apikey.PermissionDeliveriesRead), deliveryHandler.ListAttempts)
	api.GET("/events/:eventID/deliveries", RequirePermission(apikey.PermissionDeliveriesRead), deliveryHandler.ListByEvent)
	api.POST("/deliveries/:id/replay", RequirePermission(apikey.PermissionDeliveriesReplay), deliveryHandler.Replay)

	api.GET("/endpoints/:id/subscriptions", RequirePermission(apikey.PermissionSubscriptionsRead), subscriptionHandler.List)
	api.PUT("/endpoints/:id/subscriptions", RequirePermission(apikey.PermissionSubscriptionsWrite), subscriptionHandler.ReplaceAll)
	api.DELETE("/endpoints/:id/subscriptions/:eventType", RequirePermission(apikey.PermissionSubscriptionsWrite), subscriptionHandler.Remove)

	return router
}
