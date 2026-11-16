package main

import (
	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
)

// newRouter registers every route of the API in one place.
func newRouter(health *handler.HealthHandler) *gin.Engine {
	r := gin.Default()

	r.GET("/health", health.Health)

	return r
}
