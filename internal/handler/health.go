package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// dbPingTimeout bounds how long /health waits for the database.
const dbPingTimeout = 2 * time.Second

// Pinger is the one thing Health needs from the database.
// *sql.DB satisfies it; tests pass a fake.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// HealthHandler reports whether the API and its database are up.
type HealthHandler struct {
	db Pinger
}

// NewHealthHandler returns a HealthHandler that checks db on every request.
func NewHealthHandler(db Pinger) *HealthHandler {
	return &HealthHandler{db: db}
}

// Health returns 200 when the database answers a ping, 503 otherwise.
//
// @Summary   Health check
// @Tags      health
// @Produce   json
// @Success   200  {object}  map[string]string  "status and db are up"
// @Failure   503  {object}  map[string]string  "database is down"
// @Router    /health [get]
func (h *HealthHandler) Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbPingTimeout)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "db": "down"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "up"})
}
