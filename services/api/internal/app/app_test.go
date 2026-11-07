package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"campusflow/services/api/internal/config"
	"campusflow/services/api/internal/store/pgtest"
	"github.com/gin-gonic/gin"
)

type client struct {
	t      *testing.T
	router *gin.Engine
}

func newClient(t *testing.T) client { return newClientWith(t, "") }

func newClientWith(t *testing.T, databaseURL string) client {
	t.Helper()
	// Tests sign in many times from one address; TestLoginRateLimit covers
	// the limit itself.
	return newClientWithConfig(t, databaseURL, 1000)
}

func newClientWithConfig(t *testing.T, databaseURL string, loginBurst int) client {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router, closeApp, err := New(context.Background(), config.Config{
		LoginBurst:    loginBurst,
		DatabaseURL:   databaseURL,
		MigrationsDir: pgtest.MigrationsDir(),
		JWTSecret:     []byte("test-secret-that-is-at-least-32-bytes-long"),
		SessionTTL:    time.Hour,
		Bootstrap:     config.BootstrapAdmin{Email: "root@example.com", Name: "Root", Password: "root-password"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeApp)
	return client{t: t, router: router}
}

// do sends a request and decodes the JSON body into a map.
func (c client) do(method, path, token, body string) (int, map[string]any) {
	c.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	c.router.ServeHTTP(response, request)
	decoded := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &decoded)
	return response.Code, decoded
}

func (c client) login(email, password string) string {
	c.t.Helper()
	code, body := c.do(http.MethodPost, "/api/v1/auth/login", "", `{"email":"`+email+`","password":"`+password+`"}`)
	if code != http.StatusOK {
		c.t.Fatalf("login %s: %d %v", email, code, body)
	}
	return body["data"].(map[string]any)["token"].(string)
}

func data(body map[string]any) map[string]any { return body["data"].(map[string]any) }

func TestEndpointsRequireLogin(t *testing.T) {
	c := newClient(t)
	for _, path := range []string{"/api/v1/users", "/api/v1/facilities", "/api/v1/auth/me"} {
		if code, _ := c.do(http.MethodGet, path, "", ""); code != http.StatusUnauthorized {
			t.Fatalf("%s without token: expected 401, got %d", path, code)
		}
		if code, _ := c.do(http.MethodGet, path, "not-a-token", ""); code != http.StatusUnauthorized {
			t.Fatalf("%s with bad token: expected 401, got %d", path, code)
		}
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/health", "", ""); code != http.StatusOK {
		t.Fatalf("health should stay public, got %d", code)
	}
}

func TestLoginFlow(t *testing.T) {
	c := newClient(t)
	if code, _ := c.do(http.MethodPost, "/api/v1/auth/login", "", `{"email":"root@example.com","password":"wrong-password"}`); code != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d", code)
	}
	token := c.login("root@example.com", "root-password")

	code, body := c.do(http.MethodGet, "/api/v1/auth/me", token, "")
	if code != http.StatusOK || data(body)["role"] != "super_admin" {
		t.Fatalf("me: %d %v", code, body)
	}
	if code, _ := c.do(http.MethodPost, "/api/v1/auth/logout", token, ""); code != http.StatusNoContent {
		t.Fatalf("logout: expected 204, got %d", code)
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/auth/me", token, ""); code != http.StatusUnauthorized {
		t.Fatalf("token after logout: expected 401, got %d", code)
	}
}

func TestRolesAndOwnership(t *testing.T) {
	t.Run("memory", func(t *testing.T) { rolesAndOwnership(t, newClient(t)) })
	t.Run("postgres", func(t *testing.T) {
		rolesAndOwnership(t, newClientWith(t, pgtest.EmptyURL(t)))
	})
}

func rolesAndOwnership(t *testing.T, c client) {
	root := c.login("root@example.com", "root-password")

	// The admin creates a faculty member, who can then log in.
	code, body := c.do(http.MethodPost, "/api/v1/users", root, `{"email":"f@example.com","full_name":"Faculty One","role":"faculty","password":"faculty-pass"}`)
	if code != http.StatusCreated {
		t.Fatalf("create user: %d %v", code, body)
	}
	if _, leaked := data(body)["password"]; leaked {
		t.Fatal("password returned in response")
	}
	faculty := c.login("f@example.com", "faculty-pass")
	c.do(http.MethodPost, "/api/v1/users", root, `{"email":"g@example.com","full_name":"Faculty Two","role":"faculty","password":"faculty-pass"}`)
	other := c.login("g@example.com", "faculty-pass")

	// Faculty cannot manage users or create rooms.
	if code, _ := c.do(http.MethodGet, "/api/v1/users", faculty, ""); code != http.StatusForbidden {
		t.Fatalf("faculty listing users: expected 403, got %d", code)
	}
	if code, _ := c.do(http.MethodPost, "/api/v1/facilities", faculty, `{"code":"A-101","name":"Room A","capacity":40}`); code != http.StatusForbidden {
		t.Fatalf("faculty creating room: expected 403, got %d", code)
	}

	// The admin creates a room; faculty can see it and book it.
	code, body = c.do(http.MethodPost, "/api/v1/facilities", root, `{"code":"A-101","name":"Room A","capacity":40}`)
	if code != http.StatusCreated {
		t.Fatalf("create room: %d %v", code, body)
	}
	roomID := int(data(body)["id"].(float64))
	code, body = c.do(http.MethodPost, "/api/v1/facilities", root, `{"code":"LAB-1","name":"Lab","capacity":30,"is_laboratory":true}`)
	if code != http.StatusCreated || data(body)["is_laboratory"] != true {
		t.Fatalf("create lab: %d %v", code, body)
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/facilities", faculty, ""); code != http.StatusOK {
		t.Fatalf("faculty listing rooms: %d", code)
	}
	path := "/api/v1/facilities/" + itoa(roomID) + "/reservations"
	day := time.Now().UTC().Add(48 * time.Hour).Truncate(24 * time.Hour)
	at := func(offset time.Duration) string { return day.Add(offset).Format(time.RFC3339) }
	code, body = c.do(http.MethodPost, path, faculty, `{"user":"someone-else","starts_at":"`+at(9*time.Hour)+`","ends_at":"`+at(10*time.Hour)+`","purpose":"Lecture"}`)
	if code != http.StatusCreated {
		t.Fatalf("book room: %d %v", code, body)
	}
	reservation := data(body)
	if reservation["reserved_by"] == "someone-else" {
		t.Fatal("booking owner was taken from the request body instead of the token")
	}
	reservationPath := "/api/v1/reservations/" + itoa(int(reservation["id"].(float64)))

	code, body = c.do(http.MethodGet, path+"?from="+at(0)+"&to="+at(24*time.Hour), other, "")
	if list, _ := body["data"].([]any); code != http.StatusOK || len(list) != 1 {
		t.Fatalf("list reservations: %d %v", code, body)
	}
	code, body = c.do(http.MethodGet, path+"?from="+at(720*time.Hour)+"&to="+at(744*time.Hour), other, "")
	if list, ok := body["data"].([]any); code != http.StatusOK || !ok || len(list) != 0 {
		t.Fatalf("empty window should give an empty list: %d %v", code, body)
	}
	if code, _ := c.do(http.MethodGet, path+"?from=bad", other, ""); code != http.StatusBadRequest {
		t.Fatalf("bad from: expected 400, got %d", code)
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/facilities/999999/reservations", other, ""); code != http.StatusNotFound {
		t.Fatalf("unknown room: expected 404, got %d", code)
	}

	// Another faculty member cannot cancel it; the owner can.
	if code, _ := c.do(http.MethodDelete, reservationPath, other, ""); code != http.StatusForbidden {
		t.Fatalf("other user cancelling: expected 403, got %d", code)
	}
	if code, _ := c.do(http.MethodDelete, reservationPath, faculty, ""); code != http.StatusNoContent {
		t.Fatalf("owner cancelling: expected 204, got %d", code)
	}
}

func itoa(value int) string {
	b, _ := json.Marshal(value)
	return string(b)
}

const scheduleBody = `{"term_id":1,"offerings":[{"id":1,"faculty_id":"f1","section_id":1,"required_slots":2}],"slots":[{"weekday":1,"start":9,"end":10,"room_id":1},{"weekday":2,"start":9,"end":10,"room_id":1}]}`

func TestScheduleJobsNeedADatabase(t *testing.T) {
	c := newClient(t)
	root := c.login("root@example.com", "root-password")
	if code, _ := c.do(http.MethodPost, "/api/v1/schedules/jobs", root, scheduleBody); code != http.StatusServiceUnavailable {
		t.Fatalf("without a database: expected 503, got %d", code)
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/timetables/1/approve"},
		{http.MethodPost, "/api/v1/timetables/1/reject"},
		{http.MethodPost, "/api/v1/timetables/1/publish"},
		{http.MethodGet, "/api/v1/terms/1/timetable"},
	} {
		if code, _ := c.do(route.method, route.path, root, `{}`); code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s without a database: expected 503, got %d", route.method, route.path, code)
		}
	}
}

func TestScheduleJobs(t *testing.T) {
	c := newClientWith(t, pgtest.EmptyURL(t))
	root := c.login("root@example.com", "root-password")
	c.do(http.MethodPost, "/api/v1/users", root, `{"email":"f@example.com","full_name":"Faculty","role":"faculty","password":"faculty-pass"}`)
	faculty := c.login("f@example.com", "faculty-pass")

	if code, _ := c.do(http.MethodPost, "/api/v1/schedules/jobs", faculty, scheduleBody); code != http.StatusForbidden {
		t.Fatalf("faculty queueing: expected 403, got %d", code)
	}
	for name, body := range map[string]string{
		"missing term":   `{"offerings":[{"id":1,"required_slots":1}],"slots":[{"weekday":1,"start":9,"end":10,"room_id":1}]}`,
		"unknown field":  strings.Replace(scheduleBody, `"term_id"`, `"term":1,"term_id"`, 1),
		"bad weekday":    strings.Replace(scheduleBody, `"weekday":2`, `"weekday":9`, 1),
		"duplicate slot": strings.Replace(scheduleBody, `"weekday":2`, `"weekday":1`, 1),
		"not json":       `{`,
	} {
		if code, body := c.do(http.MethodPost, "/api/v1/schedules/jobs", root, body); code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d %v", name, code, body)
		}
	}

	code, body := c.do(http.MethodPost, "/api/v1/schedules/jobs", root, scheduleBody)
	if code != http.StatusAccepted || data(body)["status"] != "queued" {
		t.Fatalf("queue: %d %v", code, body)
	}
	id := itoa(int(data(body)["id"].(float64)))

	code, body = c.do(http.MethodGet, "/api/v1/schedules/jobs/"+id, root, "")
	if code != http.StatusOK || data(body)["status"] != "queued" || data(body)["term_id"] != float64(1) {
		t.Fatalf("get: %d %v", code, body)
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/schedules/jobs/999999", root, ""); code != http.StatusNotFound {
		t.Fatalf("missing job: expected 404, got %d", code)
	}
	code, body = c.do(http.MethodGet, "/api/v1/schedules/jobs", root, "")
	if code != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("list: %d %v", code, body)
	}
}

func TestLoginRateLimit(t *testing.T) {
	c := newClientWithConfig(t, "", 3)
	codes := []int{}
	for range 4 {
		code, _ := c.do(http.MethodPost, "/api/v1/auth/login", "", `{"email":"nobody@example.com","password":"wrong-password"}`)
		codes = append(codes, code)
	}
	if codes[2] != http.StatusUnauthorized || codes[3] != http.StatusTooManyRequests {
		t.Fatalf("expected 401s then 429 once over the limit, got %v", codes)
	}
}
