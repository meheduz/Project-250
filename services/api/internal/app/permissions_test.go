package app

import (
	"net/http"
	"testing"

	"campusflow/services/api/internal/store/pgtest"
)

func TestUserPermissions(t *testing.T) {
	t.Run("memory", func(t *testing.T) { userPermissions(t, newClient(t)) })
	t.Run("postgres", func(t *testing.T) {
		userPermissions(t, newClientWith(t, pgtest.EmptyURL(t)))
	})
}

func userPermissions(t *testing.T, c client) {
	root := c.login("root@example.com", "root-password")
	create := func(token, email, role string) (int, map[string]any) {
		return c.do(http.MethodPost, "/api/v1/users", token, `{"email":"`+email+`","full_name":"Test","role":"`+role+`","password":"test-password"}`)
	}
	account := func(email, role string) (id, token string) {
		code, body := create(root, email, role)
		if code != http.StatusCreated {
			t.Fatalf("create %s: %d %v", role, code, body)
		}
		return data(body)["id"].(string), c.login(email, "test-password")
	}
	expect := func(what string, want int, method, path, token, body string) {
		t.Helper()
		if code, response := c.do(method, path, token, body); code != want {
			t.Errorf("%s: expected %d, got %d %v", what, want, code, response)
		}
	}
	_, dept := account("dept@example.com", "department_admin")
	hodID, hod := account("hod@example.com", "hod")
	studentID, student := account("student@example.com", "student")
	path := "/api/v1/users/" + studentID

	// Nobody can hand out a role they could not manage.
	for _, role := range []string{"super_admin", "department_admin"} {
		if code, body := create(dept, role+"@example.com", role); code != http.StatusForbidden {
			t.Errorf("department admin creating %s: %d %v", role, code, body)
		}
		expect("department admin promoting to "+role, http.StatusForbidden, http.MethodPatch, path, dept, `{"full_name":"x","role":"`+role+`"}`)
	}
	for _, role := range []string{"super_admin", "hod", "facility_manager"} {
		expect("hod promoting to "+role, http.StatusForbidden, http.MethodPatch, path, hod, `{"full_name":"x","role":"`+role+`"}`)
	}
	expect("hod deactivating by update", http.StatusForbidden, http.MethodPatch, path, hod, `{"full_name":"x","role":"student","active":false}`)
	expect("hod editing a student", http.StatusOK, http.MethodPatch, path, hod, `{"full_name":"x","role":"student"}`)

	// Bad input is the caller's error.
	for name, body := range map[string]string{
		"short password": `{"email":"a@example.com","full_name":"A","role":"student","password":"short"}`,
		"long password":  `{"email":"a@example.com","full_name":"A","role":"student","password":"0123456789012345678901234567890123456789012345678901234567890123456789012"}`,
		"bad email":      `{"email":"nope","full_name":"A","role":"student","password":"test-password"}`,
	} {
		expect(name, http.StatusBadRequest, http.MethodPost, "/api/v1/users", root, body)
	}

	// Role changes and deactivation apply to tokens already issued.
	expect("hod before demotion", http.StatusOK, http.MethodGet, "/api/v1/users", hod, "")
	expect("demote", http.StatusOK, http.MethodPatch, "/api/v1/users/"+hodID, root, `{"full_name":"x","role":"student"}`)
	expect("hod after demotion", http.StatusForbidden, http.MethodGet, "/api/v1/users", hod, "")
	expect("student before deactivation", http.StatusOK, http.MethodGet, "/api/v1/auth/me", student, "")
	expect("deactivate", http.StatusOK, http.MethodPost, path+"/deactivate", root, "")
	expect("student after deactivation", http.StatusUnauthorized, http.MethodGet, "/api/v1/auth/me", student, "")
}

func TestUnknownDepartmentAndPastBooking(t *testing.T) {
	c := newClientWith(t, pgtest.EmptyURL(t))
	root := c.login("root@example.com", "root-password")
	code, body := c.do(http.MethodPost, "/api/v1/users", root, `{"email":"d@example.com","full_name":"D","role":"student","department_id":999,"password":"test-password"}`)
	if code != http.StatusBadRequest || body["error"] != "department does not exist" {
		t.Fatalf("unknown department: %d %v", code, body)
	}
	_, body = c.do(http.MethodPost, "/api/v1/facilities", root, `{"code":"A-1","name":"A","capacity":10}`)
	path := "/api/v1/facilities/" + itoa(int(data(body)["id"].(float64))) + "/reservations"
	code, body = c.do(http.MethodPost, path, root, `{"starts_at":"2020-01-06T09:00:00Z","ends_at":"2020-01-06T10:00:00Z","purpose":"Old"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("past booking: %d %v", code, body)
	}
}
