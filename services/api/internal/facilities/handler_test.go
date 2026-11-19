package facilities

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHandlerBookingApproval(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := NewServiceWithStore(NewMemoryStore())
	room, err := service.Create(context.Background(), Input{Name: "Room", Code: "R-9", Capacity: 30})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service)
	var decisions []string
	handler.OnDecision = func(_ context.Context, item Reservation, approved bool, reason string) {
		decisions = append(decisions, item.ReservedBy+":"+strconv.FormatBool(approved)+":"+reason)
	}
	router := gin.New()
	group := router.Group("", func(c *gin.Context) {
		c.Set("user_id", c.GetHeader("X-User"))
		c.Set("role", c.GetHeader("X-Role"))
	})
	requireManager := func(c *gin.Context) {
		if !isManager(c.GetString("role")) {
			c.AbortWithStatus(http.StatusForbidden)
		}
	}
	handler.Routes(group, requireManager)
	call := func(method, path, user, role, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-User", user)
		request.Header.Set("X-Role", role)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	start := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Hour)
	book := func(user, role string, offset time.Duration) *httptest.ResponseRecorder {
		body := `{"starts_at":"` + start.Add(offset).Format(time.RFC3339) + `","ends_at":"` + start.Add(offset+time.Hour).Format(time.RFC3339) + `","purpose":"Meeting"}`
		return call("POST", "/facilities/"+strconv.FormatInt(room.ID, 10)+"/reservations", user, role, body)
	}

	created := func(response *httptest.ResponseRecorder, status string) string {
		t.Helper()
		var body struct{ Data Reservation }
		if response.Code != 201 || json.Unmarshal(response.Body.Bytes(), &body) != nil || body.Data.Status != status {
			t.Fatalf("booking: %d %s", response.Code, response.Body)
		}
		return strconv.FormatInt(body.Data.ID, 10)
	}
	request := created(book("student-1", "student", 0), StatusPending)
	staff := created(book("teacher-1", "faculty", 2*time.Hour), StatusApproved)
	if response := call("GET", "/reservations/pending", "student-1", "student", ""); response.Code != 403 {
		t.Fatalf("student lists pending: %d", response.Code)
	}
	if response := call("POST", "/reservations/"+request+"/approve", "student-1", "student", ""); response.Code != 403 {
		t.Fatalf("student approves: %d", response.Code)
	}
	response := call("GET", "/reservations/pending", "manager-1", "facility_manager", "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"facility_code":"R-9"`) {
		t.Fatalf("pending: %d %s", response.Code, response.Body)
	}
	if response := call("GET", "/me/reservations", "student-1", "student", ""); response.Code != 200 || strings.Count(response.Body.String(), `"id"`) != 1 {
		t.Fatalf("mine: %d %s", response.Code, response.Body)
	}
	if response := call("POST", "/reservations/"+request+"/approve", "manager-1", "facility_manager", ""); response.Code != 200 {
		t.Fatalf("approve: %d %s", response.Code, response.Body)
	}
	if response := call("POST", "/reservations/"+request+"/approve", "manager-1", "facility_manager", ""); response.Code != 409 {
		t.Fatalf("approve twice: %d", response.Code)
	}
	second := created(book("student-1", "student", 4*time.Hour), StatusPending)
	if response := call("POST", "/reservations/"+second+"/reject", "admin-1", "department_admin", `{"reason":"Room is closed for cleaning"}`); response.Code != 204 {
		t.Fatalf("reject: %d %s", response.Code, response.Body)
	}
	if response := call("POST", "/reservations/"+staff+"/reject", "admin-1", "department_admin", ""); response.Code != 409 {
		t.Fatalf("reject approved booking: %d", response.Code)
	}
	want := []string{"student-1:true:", "student-1:false:Room is closed for cleaning"}
	if strings.Join(decisions, "|") != strings.Join(want, "|") {
		t.Fatalf("decisions: %v", decisions)
	}
}
