package main

import (
	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
)

// newRouter registers every route of the API in one place.
func newRouter() *gin.Engine {
	r := gin.Default()

	r.GET("/health", handler.Health)

	return r
}
