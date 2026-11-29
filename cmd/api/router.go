package main

import (
	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
)

// newRouter registers every route of the API in one place.
func newRouter(health *handler.HealthHandler, tx *handler.TransactionHandler, imp *handler.ImportHandler, stats *handler.StatsHandler) *gin.Engine {
	r := gin.Default()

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
