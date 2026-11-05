package httpapi

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gin-gonic/gin"
	"net/http"
	"time"
)

type RouterConfig struct {
	Version string
	Now     func() time.Time
	// Register adds routes under /api/<version>.
	Register func(api *gin.RouterGroup)
}

func NewRouter(config RouterConfig) *gin.Engine {
	if config.Version == "" {
		config.Version = "v1"
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	router := gin.New()
	// Use the TCP peer address as the client IP; no proxy headers are trusted.
	_ = router.SetTrustedProxies(nil)
	router.Use(gin.Recovery(), RequestID(), AccessLog(config.Now))
	router.GET("/health", Health)
	api := router.Group("/api/" + config.Version)
	api.GET("/health", Health)
	api.GET("/meta", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"version": config.Version, "service": "campusflow-api"})
	})
	if config.Register != nil {
		config.Register(api)
	}
	return router
}
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = newRequestID()
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}
func AccessLog(now func() time.Time) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := now()
		c.Next()
		c.Set("request_started_at", started)
		c.Header("X-Response-Time", now().Sub(started).String())
	}
}
func JSONError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "request_id": c.GetString("request_id")})
}

func newRequestID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(buf)
}
