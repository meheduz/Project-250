package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"campusflow/services/api/internal/store/pgtest"
)

// publicRoutes are the only routes reachable without signing in. A new route
// that does not require authentication fails this test until listed here.
var publicRoutes = map[string]bool{
	"GET /health":             true,
	"GET /api/v1/health":      true,
	"GET /api/v1/meta":        true,
	"POST /api/v1/auth/login": true,
	// Single sign-on: the identity provider authenticates the person.
	"GET /api/v1/auth/oidc":           true,
	"POST /api/v1/auth/oidc/start":    true,
	"POST /api/v1/auth/oidc/callback": true,
	// Authenticated by the secret token in the URL instead of a session.
	"GET /api/v1/calendar/:file": true,
}

func TestEveryRouteRequiresSignIn(t *testing.T) {
	c := newClientWith(t, pgtest.EmptyURL(t))
	routes := c.router.Routes()
	if len(routes) < 60 {
		t.Fatalf("expected the full route table, got %d routes", len(routes))
	}
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if publicRoutes[key] {
			continue
		}
		path := strings.NewReplacer(":id", "1", ":user", "00000000-0000-0000-0000-000000000000").Replace(route.Path)
		response := httptest.NewRecorder()
		c.router.ServeHTTP(response, httptest.NewRequest(route.Method, path, strings.NewReader("{}")))
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session: expected 401, got %d", key, response.Code)
		}
	}
}
