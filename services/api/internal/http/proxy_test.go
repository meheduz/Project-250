package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProxyAuth(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	router := NewRouter(RouterConfig{ProxySecret: secret, Logf: func(string, ...any) {}, Register: func(api *gin.RouterGroup) {
		api.GET("/whoami", func(c *gin.Context) {
			if c.GetHeader(ProxySecretHeader) != "" {
				t.Error("the secret reached the handler")
			}
			c.String(http.StatusOK, c.ClientIP())
		})
	}})
	call := func(path string, headers map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.RemoteAddr = "10.0.0.9:4321"
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	for _, headers := range []map[string]string{nil, {ProxySecretHeader: "wrong"}, {ProxySecretHeader: secret + "x"}} {
		if code := call("/api/v1/whoami", headers).Code; code != http.StatusForbidden {
			t.Fatalf("headers %v: expected 403, got %d", headers, code)
		}
	}
	if code := call("/health", nil).Code; code != http.StatusOK {
		t.Fatalf("health check should not need the secret, got %d", code)
	}
	response := call("/api/v1/whoami", map[string]string{ProxySecretHeader: secret, ClientIPHeader: "198.51.100.7", "X-Forwarded-For": "203.0.113.1"})
	if response.Code != http.StatusOK || response.Body.String() != "198.51.100.7" {
		t.Fatalf("client IP from the web app: got %d %q", response.Code, response.Body.String())
	}
	response = call("/api/v1/whoami", map[string]string{ProxySecretHeader: secret, ClientIPHeader: "not-an-ip"})
	if response.Code != http.StatusOK || response.Body.String() != "10.0.0.9" {
		t.Fatalf("invalid client IP should fall back to the peer: got %d %q", response.Code, response.Body.String())
	}
}

func TestProxyAuthOffWithoutSecret(t *testing.T) {
	router := NewRouter(RouterConfig{Logf: func(string, ...any) {}, Register: func(api *gin.RouterGroup) {
		api.GET("/whoami", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	}})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/whoami", nil)
	request.RemoteAddr = "10.0.0.9:4321"
	request.Header.Set(ClientIPHeader, "198.51.100.7")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "10.0.0.9" {
		t.Fatalf("without a secret the header must be ignored: got %d %q", response.Code, response.Body.String())
	}
}
