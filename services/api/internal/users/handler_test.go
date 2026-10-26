package users

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"github.com/gin-gonic/gin"
)

func testRouter() (*gin.Engine, *Service) {
	gin.SetMode(gin.TestMode); service := NewService(NewMemoryRepository()); router := gin.New(); router.Use(func(c *gin.Context) { c.Set("role", string(RoleSuperAdmin)); c.Next() }); NewHandler(service).Routes(router.Group("/api")); return router, service
}

func TestHandlerCreatesAndReadsUser(t *testing.T) {
	router, _ := testRouter(); request := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"email":"a@example.com","full_name":"A User","role":"student"}`)); request.Header.Set("Content-Type", "application/json"); request.Header.Set("X-Initial-Password", "password1"); response := httptest.NewRecorder(); router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated { t.Fatalf("expected 201, got %d: %s", response.Code, response.Body.String()) }
}

func TestHandlerRejectsMalformedJSON(t *testing.T) {
	router, _ := testRouter(); request := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader("{")); request.Header.Set("Content-Type", "application/json"); response := httptest.NewRecorder(); router.ServeHTTP(response, request); if response.Code != http.StatusBadRequest { t.Fatalf("expected 400, got %d", response.Code) }
}

func TestHandlerListsUsers(t *testing.T) {
	router, service := testRouter(); _, err := service.Create(httptest.NewRequest(http.MethodGet, "/", nil).Context(), RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleStudent}, "password1"); if err != nil { t.Fatal(err) }; response := httptest.NewRecorder(); router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/users?role=student", nil)); if response.Code != http.StatusOK { t.Fatalf("expected 200, got %d", response.Code) }
}

func TestHandlerReturnsNotFound(t *testing.T) {
	router, _ := testRouter(); response := httptest.NewRecorder(); router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/users/missing", nil)); if response.Code != http.StatusNotFound { t.Fatalf("expected 404, got %d", response.Code) }
}

func TestHandlerUpdatesUser(t *testing.T) {
	router, service := testRouter(); created, err := service.Create(httptest.NewRequest(http.MethodGet, "/", nil).Context(), RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleStudent}, "password1"); if err != nil { t.Fatal(err) }; body := strings.NewReader(`{"full_name":"Updated","role":"faculty"}`); response := httptest.NewRecorder(); request := httptest.NewRequest(http.MethodPatch, "/api/users/"+created.ID, body); request.Header.Set("Content-Type", "application/json"); router.ServeHTTP(response, request); if response.Code != http.StatusOK { t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String()) }
}

func TestHandlerDeactivatesUser(t *testing.T) {
	router, service := testRouter(); created, err := service.Create(httptest.NewRequest(http.MethodGet, "/", nil).Context(), RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleStudent}, "password1"); if err != nil { t.Fatal(err) }; response := httptest.NewRecorder(); router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/users/"+created.ID+"/deactivate", nil)); if response.Code != http.StatusOK { t.Fatalf("expected 200, got %d", response.Code) }
}
