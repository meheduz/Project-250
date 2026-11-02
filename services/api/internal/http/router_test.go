package httpapi

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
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
