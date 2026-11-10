package httpapi

import (
	"crypto/subtle"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	// ProxySecretHeader carries the secret shared with the web app.
	ProxySecretHeader = "X-CampusFlow-Proxy-Secret"
	// ClientIPHeader carries the browser's address as the web app saw it.
	ClientIPHeader = "X-CampusFlow-Client-IP"
)

// ProxyAuth makes the API answer only the web app, for deployments where the
// API is reachable from the internet and the web app has no fixed address to
// trust (the web app on Vercel, the API on Render). Every request except the
// health checks must carry secret in X-CampusFlow-Proxy-Secret, or it gets
// 403. A request that does carry it may name the browser's address in
// X-CampusFlow-Client-IP; that becomes the request's client IP, which login
// rate limiting and the access log use. With an empty secret it does nothing,
// and the TrustedProxies setting decides the client IP as before.
func ProxyAuth(secret string) gin.HandlerFunc {
	if secret == "" {
		return func(c *gin.Context) { c.Next() }
	}
	want := []byte(secret)
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path == "/health" || path == "/api/v1/health" {
			c.Next()
			return
		}
		got := []byte(c.GetHeader(ProxySecretHeader))
		c.Request.Header.Del(ProxySecretHeader)
		if subtle.ConstantTimeCompare(got, want) != 1 {
			JSONError(c, http.StatusForbidden, "forbidden")
			return
		}
		if ip := net.ParseIP(c.GetHeader(ClientIPHeader)); ip != nil {
			// gin's ClientIP falls back to RemoteAddr when the peer is not a
			// trusted proxy, which it is not when TrustedProxies is empty.
			c.Request.RemoteAddr = net.JoinHostPort(ip.String(), "0")
		}
		c.Request.Header.Del(ClientIPHeader)
		c.Next()
	}
}
