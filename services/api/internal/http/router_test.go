package httpapi

import (
	"context"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRouterHealth(t *testing.T) {
	router := NewRouter(RouterConfig{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
}
func TestVersionedRoutes(t *testing.T) {
	router := NewRouter(RouterConfig{Version: "v2"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v2/meta", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("request id missing")
	}
}
func TestRequestIDPreserved(t *testing.T) {
	router := NewRouter(RouterConfig{})
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.Header.Set("X-Request-ID", "client-id")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Header().Get("X-Request-ID") != "client-id" {
		t.Fatal("request id was not preserved")
	}
}
func TestAccessTiming(t *testing.T) {
	current := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	router := NewRouter(RouterConfig{Now: func() time.Time { return current }})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Header().Get("X-Response-Time") == "" {
		t.Fatal("response timing missing")
	}
}
func TestJSONError(t *testing.T) {
	router := NewRouter(RouterConfig{})
	router.GET("/error", func(c *gin.Context) { JSONError(c, http.StatusBadRequest, "bad request") })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/error", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatal("wrong error status")
	}
}

func TestHealthReportsUnready(t *testing.T) {
	ready := errors.New("database down")
	router := NewRouter(RouterConfig{Ready: func(context.Context) error { return ready }})
	for _, path := range []string{"/health", "/api/v1/health"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s while unready: expected 503, got %d", path, response.Code)
		}
	}
	ready = nil
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("once ready: expected 200, got %d", response.Code)
	}
}

func TestAccessLogLine(t *testing.T) {
	var lines []string
	router := NewRouter(RouterConfig{Logf: func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/meta?token=secret", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	if len(lines) != 1 {
		t.Fatalf("expected one log line (health checks are not logged), got %q", lines)
	}
	if !strings.Contains(lines[0], "route=/api/v1/meta") || !strings.Contains(lines[0], "status=200") || strings.Contains(lines[0], "secret") {
		t.Fatalf("unexpected log line %q", lines[0])
	}
}
