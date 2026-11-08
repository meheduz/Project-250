package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestBodyLimitAndHeaders(t *testing.T) {
	router := NewRouter(RouterConfig{Register: func(api *gin.RouterGroup) {
		api.POST("/echo", func(c *gin.Context) {
			if _, err := io.ReadAll(c.Request.Body); err != nil {
				c.Status(http.StatusRequestEntityTooLarge)
				return
			}
			c.Status(http.StatusNoContent)
		})
	}})
	big := strings.Repeat("x", MaxBodyBytes+1)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/echo", strings.NewReader(big)))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: expected 413, got %d", response.Code)
	}
	// Without Content-Length the reader limit still applies.
	request := httptest.NewRequest(http.MethodPost, "/api/v1/echo", io.NopCloser(strings.NewReader(big)))
	request.ContentLength = -1
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized body: expected 413, got %d", response.Code)
	}
	for header, want := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY"} {
		if got := response.Header().Get(header); got != want {
			t.Fatalf("%s: expected %q, got %q", header, want, got)
		}
	}
}

func TestPanicGivesGenericError(t *testing.T) {
	router := NewRouter(RouterConfig{Logf: func(string, ...any) {}, Register: func(api *gin.RouterGroup) {
		api.GET("/boom", func(*gin.Context) { panic("database password is hunter2") })
	}})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/boom", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "hunter2") || !strings.Contains(response.Body.String(), "request_id") {
		t.Fatalf("unexpected panic response %d %s", response.Code, response.Body.String())
	}
}

func TestIPLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	limiter := NewIPLimiter(time.Minute, 2, func() time.Time { return now })
	router := NewRouter(RouterConfig{TrustedProxies: []string{"10.0.0.2"}, Logf: func(string, ...any) {}, Register: func(api *gin.RouterGroup) {
		api.POST("/login", limiter.Middleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	}})
	try := func(peer, forwarded string) int {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/login", nil)
		request.RemoteAddr = peer + ":1234"
		if forwarded != "" {
			request.Header.Set("X-Forwarded-For", forwarded)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response.Code
	}
	// Through the trusted proxy, each forwarded client gets its own bucket.
	for attempt := 1; attempt <= 2; attempt++ {
		if code := try("10.0.0.2", "198.51.100.1"); code != 200 {
			t.Fatalf("attempt %d: expected 200, got %d", attempt, code)
		}
	}
	if code := try("10.0.0.2", "198.51.100.1"); code != http.StatusTooManyRequests {
		t.Fatalf("third attempt: expected 429, got %d", code)
	}
	if try("10.0.0.2", "198.51.100.2") != 200 {
		t.Fatal("another client behind the proxy should not share the bucket")
	}
	// An untrusted peer cannot pick its bucket by forging the header.
	try("203.0.113.9", "1.1.1.1")
	try("203.0.113.9", "2.2.2.2")
	if code := try("203.0.113.9", "3.3.3.3"); code != http.StatusTooManyRequests {
		t.Fatalf("forged X-Forwarded-For bypassed the limit: got %d", code)
	}
	now = now.Add(time.Minute)
	if try("10.0.0.2", "198.51.100.1") != 200 {
		t.Fatal("bucket should refill")
	}
}
