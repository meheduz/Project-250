package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"campusflow/services/api/internal/store/pgtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestDepartmentWorkload covers a department's weekly limit per teacher: who
// may set it, how it combines with a teacher's own limit, the workload
// report, assigning offerings and generating a timetable.
func TestDepartmentWorkload(t *testing.T) {
	url := pgtest.EmptyURL(t)
	a := api{client: newClientWith(t, url), t: t}
	root := a.login("root@example.com", "root-password")
	cse := a.id("/departments", root, obj{"name": "Computer Science and Engineering", "code": "CSE"})
	eee := a.id("/departments", root, obj{"name": "Electrical and Electronic Engineering", "code": "EEE"})
	user := func(email, role string, department int) (string, string) {
		body := a.want(http.StatusCreated, http.MethodPost, "/users", root, obj{"email": email, "full_name": email, "role": role, "password": "test-password", "department_id": department})
		return data(body)["id"].(string), a.login(email, "test-password")
	}
	_, admin := user("cse-admin@example.com", "department_admin", cse)
	_, hod := user("cse-hod@example.com", "hod", cse)
	_, eeeHod := user("eee-hod@example.com", "hod", eee)
	rahimID, _ := user("rahim@example.com", "faculty", cse)
	nusratID, _ := user("nusrat@example.com", "faculty", cse)
	_, teacher := user("sadia@example.com", "faculty", cse)

	limit := func(department int) string { return "/departments/" + itoa(department) + "/workload" }
	a.want(http.StatusForbidden, http.MethodPut, limit(cse), teacher, obj{"max_weekly_sessions": 4})
	a.want(http.StatusForbidden, http.MethodPut, limit(cse), eeeHod, obj{"max_weekly_sessions": 4}) // another department's head
	a.want(http.StatusBadRequest, http.MethodPut, limit(cse), admin, obj{"max_weekly_sessions": 61})
	a.want(http.StatusNotFound, http.MethodPut, limit(9999), root, obj{"max_weekly_sessions": 4})
	a.want(http.StatusNoContent, http.MethodPut, limit(cse), admin, obj{"max_weekly_sessions": 6})
	a.want(http.StatusNoContent, http.MethodPut, limit(cse), hod, obj{"max_weekly_sessions": 4})
	a.want(http.StatusNoContent, http.MethodPut, limit(eee), root, obj{"max_weekly_sessions": 10})
	for _, item := range a.want(http.StatusOK, http.MethodGet, "/departments", teacher, nil)["data"].([]any) {
		department := item.(obj)
		if department["code"] == "CSE" && department["max_weekly_sessions"] != 4.0 {
			t.Fatalf("CSE limit: %v", department)
		}
	}
	// A teacher's own limit can lower the department's, not raise it.
	a.want(http.StatusNoContent, http.MethodPut, "/faculty/"+nusratID+"/workload", hod, obj{"max_weekly_sessions": 9})
	a.want(http.StatusNoContent, http.MethodPut, "/faculty/"+rahimID+"/workload", hod, obj{"max_weekly_sessions": 2})

	program := a.id("/programs", root, obj{"department_id": cse, "name": "BSc in CSE", "code": "CSE"})
	course := a.id("/courses", root, obj{"department_id": cse, "code": "CSE101", "title": "Structured Programming", "credits": 3})
	second := a.id("/courses", root, obj{"department_id": cse, "code": "CSE102", "title": "Discrete Mathematics", "credits": 3})
	section := a.id("/sections", root, obj{"program_id": program, "name": "A", "semester": 1, "student_count": 30, "session": "2025-26"})
	year := time.Now().Year() + 1
	term := a.id("/terms", root, obj{"name": "Semester 1", "starts_on": itoa(year) + "-01-03", "ends_on": itoa(year) + "-06-30"})
	offering := func(courseID int, teacherID string, sessions int) obj {
		return obj{"course_id": courseID, "section_id": section, "faculty_id": teacherID, "term_id": term, "weekly_sessions": sessions}
	}
	// Nusrat's own 9 is capped at the department's 4.
	a.want(http.StatusConflict, http.MethodPost, "/offerings", hod, offering(course, nusratID, 5))
	a.id("/offerings", hod, offering(course, nusratID, 4))
	// Rahim's own 2 is lower than the department's.
	a.want(http.StatusConflict, http.MethodPost, "/offerings", hod, offering(second, rahimID, 3))
	a.id("/offerings", hod, offering(second, rahimID, 2))

	report := a.want(http.StatusOK, http.MethodGet, "/reports/workload?term_id="+itoa(term), admin, nil)["data"].([]any)
	rows := map[string]obj{}
	for _, item := range report {
		rows[item.(obj)["full_name"].(string)] = item.(obj)
	}
	if nusrat := rows["nusrat@example.com"]; nusrat["weekly_limit"] != 4.0 || nusrat["department_max_weekly_sessions"] != 4.0 ||
		nusrat["max_weekly_sessions"] != 9.0 || nusrat["assigned_sessions"] != 4.0 || nusrat["department_code"] != "CSE" {
		t.Fatalf("Nusrat's workload: %v", nusrat)
	}
	if rahim := rows["rahim@example.com"]; rahim["weekly_limit"] != 2.0 {
		t.Fatalf("Rahim's workload: %v", rahim)
	}
	if sadia := rows["sadia@example.com"]; sadia["weekly_limit"] != 4.0 || sadia["max_weekly_sessions"] != nil {
		t.Fatalf("Sadia's workload: %v", sadia)
	}

	// Lowering the department's limit afterwards stops generation, naming
	// the teacher who is over it.
	a.id("/facilities", root, obj{"code": "R-1", "name": "Room 1", "capacity": 40})
	grid := obj{"days": []int{7, 1, 2, 3, 4}, "periods": []obj{{"start": 540, "end": 600}, {"start": 600, "end": 660}}}
	a.want(http.StatusNoContent, http.MethodPut, limit(cse), admin, obj{"max_weekly_sessions": 3})
	refused := a.want(http.StatusBadRequest, http.MethodPost, "/terms/"+itoa(term)+"/generate", hod, grid)
	if message, _ := refused["error"].(string); !strings.Contains(message, "nusrat@example.com has 4 sessions a week this term, more than their limit of 3") {
		t.Fatalf("generate: %v", refused)
	}
	// Clearing it falls back to the teachers' own limits and the default.
	a.want(http.StatusNoContent, http.MethodPut, limit(cse), admin, obj{"max_weekly_sessions": nil})
	queued := data(a.want(http.StatusAccepted, http.MethodPost, "/terms/"+itoa(term)+"/generate", hod, grid))
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var raw []byte
	if err := pool.QueryRow(context.Background(), `SELECT request->'limits' FROM schedule_jobs WHERE id = $1`, int64(queued["id"].(float64))).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var limits []any
	if err := json.Unmarshal(raw, &limits); err != nil || len(limits) != 2 {
		t.Fatalf("limits sent to the generator: %v", limits)
	}
	for _, item := range limits {
		entry := item.(obj)
		if want := map[string]float64{nusratID: 9, rahimID: 2}[entry["faculty_id"].(string)]; entry["max_sessions"] != want {
			t.Fatalf("limit: %v", entry)
		}
	}
}
