package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type RouterConfig struct {
	Version string
	Now     func() time.Time
	// Register adds routes under /api/<version>.
	Register func(api *gin.RouterGroup)
	// Ready reports whether dependencies such as the database answer. When
	// set, /health returns 503 while it fails.
	Ready func(ctx context.Context) error
	// Logf writes one access log line per request. Defaults to log.Printf.
	Logf func(format string, args ...any)
	// TrustedProxies may set X-Forwarded-For; see config.TrustedProxies.
	TrustedProxies []string
	// ProxySecret, when set, is required on every request except health
	// checks; see ProxyAuth.
	ProxySecret string
}

func NewRouter(config RouterConfig) *gin.Engine {
	if config.Version == "" {
		config.Version = "v1"
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	router := gin.New()
	// Only the listed proxies may set X-Forwarded-For; with none, the client IP
	// is the TCP peer address.
	if err := router.SetTrustedProxies(config.TrustedProxies); err != nil {
		log.Printf("invalid trusted proxies, trusting none: %v", err)
		_ = router.SetTrustedProxies(nil)
	}
	if config.Logf == nil {
		config.Logf = log.Printf
	}
	router.Use(RequestID(), Recover(), AccessLog(config.Now, config.Logf), SecurityHeaders(), ProxyAuth(config.ProxySecret), LimitBody(MaxBodyBytes))
	health := HealthCheck(config.Ready)
	router.GET("/health", health)
	api := router.Group("/api/" + config.Version)
	api.GET("/health", health)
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

// AccessLog sets X-Response-Time and logs one line per request. It logs the
// route pattern rather than the raw path when one matched, and never the
// query string, so tokens or search terms do not end up in logs.
func AccessLog(now func() time.Time, logf func(format string, args ...any)) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := now()
		c.Set("request_started_at", started)
		c.Writer.Header().Set("X-Response-Time", "0s")
		c.Next()
		elapsed := now().Sub(started)
		c.Writer.Header().Set("X-Response-Time", elapsed.String())
		if logf == nil || strings.HasSuffix(c.FullPath(), "/health") {
			return
		}
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		logf("request id=%s method=%s route=%s status=%d duration=%s ip=%s user=%s",
			c.GetString("request_id"), c.Request.Method, route, c.Writer.Status(), elapsed, c.ClientIP(), c.GetString("user_id"))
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
