package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health reports that the API process is up.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
