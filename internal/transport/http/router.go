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

	api := router.Group("/api/v1")
	api.Use(APIKeyAuth(
		deps.APIKeyAuthenticator,
		deps.LastUsedUpdater,
	))

	api.POST("/events", RequirePermission(apikey.PermissionEventsWrite), eventHandler.IngestEvent)

	api.POST("/api-keys", RequirePermission(apikey.PermissionAPIKeysWrite), apiKeyHandler.Create)
	api.GET("/api-keys", RequirePermission(apikey.PermissionAPIKeysRead), apiKeyHandler.List)
	api.DELETE("/api-keys/:id", RequirePermission(apikey.PermissionAPIKeysWrite), apiKeyHandler.Revoke)

	return router
}
