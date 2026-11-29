package main

import (
	"log/slog"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
)

// newRouter registers every route of the API in one place.
func newRouter(health *handler.HealthHandler, tx *handler.TransactionHandler, imp *handler.ImportHandler, stats *handler.StatsHandler) *gin.Engine {
	// Release mode unless GIN_MODE says otherwise: no debug route dump on stdout.
	if os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(requestLogger(), gin.Recovery())

	r.GET("/health", health.Health)

	r.GET("/categories", tx.Categories)
	r.POST("/transactions", tx.Create)
	r.GET("/transactions", tx.List)
	r.PATCH("/transactions/:id/category", tx.UpdateCategory)

	r.POST("/imports", imp.Import)

	r.GET("/stats/monthly", stats.Monthly)
	r.GET("/stats/categories", stats.ByCategory)

	return r
}

// requestLogger logs one structured line per request with slog, replacing
// Gin's default text logger.
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.InfoContext(c.Request.Context(), "request",
			"method", c.Request.Method,
			"path", c.FullPath(), // route pattern, e.g. /transactions/:id/category: no ids or query strings in logs
			"status", c.Writer.Status(),
			"took_ms", time.Since(start).Milliseconds(),
		)
	}
}
