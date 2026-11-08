package httpapi

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Health always reports ok: the process is up.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "campusflow-api"})
}

// HealthCheck also runs ready, when given, and answers 503 while it fails so
// load balancers and orchestrators stop sending traffic.
func HealthCheck(ready func(ctx context.Context) error) gin.HandlerFunc {
	if ready == nil {
		return Health
	}
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := ready(ctx); err != nil {
			log.Printf("health check failed: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "service": "campusflow-api"})
			return
		}
		Health(c)
	}
}
