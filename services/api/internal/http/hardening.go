package httpapi

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// MaxBodyBytes caps every request body. Handlers that read bodies get an
// error past this size instead of buffering without limit.
const MaxBodyBytes = 1 << 20

// LimitBody rejects bodies over max bytes.
func LimitBody(max int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > max {
			JSONError(c, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max)
		}
		c.Next()
	}
}

// SecurityHeaders marks API responses as uncacheable JSON that must never be
// framed or sniffed as another type.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

// Recover logs a panic with the request id and answers a generic 500, so no
// stack trace or internal detail reaches the client.
func Recover() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		log.Printf("panic id=%s route=%s: %v", c.GetString("request_id"), c.FullPath(), recovered)
		JSONError(c, http.StatusInternalServerError, "internal error")
	})
}

// IPLimiter is a token bucket per client IP. It complements the per-account
// lockout: that stops guessing one account's password, this stops one client
// trying many accounts. It needs the real client IP, so the web app's address
// must be listed in the trusted proxies.
type IPLimiter struct {
	mu      sync.Mutex
	every   rate.Limit
	burst   int
	now     func() time.Time
	clients map[string]*client
	lastGC  time.Time
}

type client struct {
	limiter *rate.Limiter
	seen    time.Time
}

// NewIPLimiter allows burst requests at once, refilled at one per interval.
func NewIPLimiter(interval time.Duration, burst int, now func() time.Time) *IPLimiter {
	if now == nil {
		now = time.Now
	}
	return &IPLimiter{every: rate.Every(interval), burst: burst, now: now, clients: map[string]*client{}}
}

func (l *IPLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastGC) > 10*time.Minute {
		for key, item := range l.clients {
			if now.Sub(item.seen) > 30*time.Minute {
				delete(l.clients, key)
			}
		}
		l.lastGC = now
	}
	item, ok := l.clients[ip]
	if !ok {
		item = &client{limiter: rate.NewLimiter(l.every, l.burst)}
		l.clients[ip] = item
	}
	item.seen = now
	return item.limiter.AllowN(now, 1)
}

// Middleware answers 429 with Retry-After once a client is over its limit.
func (l *IPLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(c.ClientIP()) {
			c.Header("Retry-After", "60")
			JSONError(c, http.StatusTooManyRequests, "too many requests, try again later")
			return
		}
		c.Next()
	}
}
