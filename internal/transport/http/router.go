package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

type DatabaseHealthChecker interface {
	Ping(ctx context.Context) error
}

type RouterDependencies struct {
	Database              DatabaseHealthChecker
	APIKeyAuthenticator   APIKeyAuthenticator
	LastUsedUpdater       APIKeyLastUsedUpdater
	EventIngestionService EventIngestionService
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
	api := router.Group("/api/v1")
	api.Use(APIKeyAuth(
		deps.APIKeyAuthenticator,
		deps.LastUsedUpdater,
	))

	api.POST("/events", eventHandler.IngestEvent)

	return router
}
