package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"campusflow/services/api/internal/store/pgtest"
	"campusflow/services/scheduler/worker"

	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// api is a client with helpers that fail the test on an unexpected status.
type api struct {
	client
	t *testing.T
}

func (a api) want(status int, method, path, token string, body any) map[string]any {
	a.t.Helper()
	encoded := ""
	if body != nil {
		bytes, err := json.Marshal(body)
		if err != nil {
			a.t.Fatal(err)
		}
		encoded = string(bytes)
	}
	code, response := a.do(method, "/api/v1"+path, token, encoded)
	if code != status {
		a.t.Fatalf("%s %s: expected %d, got %d %v", method, path, status, code, response)
	}
	return response
}

// id creates a record and returns its numeric id.
func (a api) id(path, token string, body any) int {
	a.t.Helper()
	return int(data(a.want(http.StatusCreated, http.MethodPost, path, token, body))["id"].(float64))
}

func (a api) count(path, token string) int {
	a.t.Helper()
	list, ok := a.want(http.StatusOK, http.MethodGet, path, token, nil)["data"].([]any)
	if !ok {
		a.t.Fatalf("%s did not return a list", path)
	}
	return len(list)
}

type obj = map[string]any

func TestModules(t *testing.T) {
	url := pgtest.EmptyURL(t)
	a := api{client: newClientWith(t, url), t: t}
	root := a.login("root@example.com", "root-password")
	user := func(email, role string) (string, string) {
		body := a.want(http.StatusCreated, http.MethodPost, "/users", root, obj{"email": email, "full_name": email, "role": role, "password": "test-password"})
		return data(body)["id"].(string), a.login(email, "test-password")
	}
	teacherID, teacher := user("teacher@example.com", "faculty")
	studentID, student := user("student@example.com", "student")
	_, hod := user("hod@example.com", "hod")
	_, keeper := user("keeper@example.com", "facility_manager")

	// Academic structure.
	department := a.id("/departments", root, obj{"name": "Computing", "code": "cse"})
	a.want(http.StatusForbidden, http.MethodPost, "/departments", teacher, obj{"name": "X", "code": "XX"})
	a.want(http.StatusConflict, http.MethodPost, "/departments", root, obj{"name": "Again", "code": "CSE"})
	a.want(http.StatusBadRequest, http.MethodPost, "/departments", root, obj{"name": ""})
	program := a.id("/programs", root, obj{"department_id": department, "name": "BSc", "code": "BSC"})
	a.want(http.StatusBadRequest, http.MethodPost, "/programs", root, obj{"department_id": 999, "name": "BSc", "code": "ZZ"})
	course := a.id("/courses", root, obj{"department_id": department, "code": "CSE101", "title": "Programming", "credits": 3.5})
	section := a.id("/sections", root, obj{"program_id": program, "name": "A", "semester": 1, "student_count": 30})
	a.want(http.StatusConflict, http.MethodDelete, "/departments/"+itoa(department), root, nil)
	a.want(http.StatusOK, http.MethodPatch, "/courses/"+itoa(course), root, obj{"department_id": department, "code": "CSE101", "title": "Programming I", "credits": 3})
	if a.count("/courses", student) != 1 {
		t.Fatal("students should see courses")
	}

	year := time.Now().Year() + 1
	day := func(month time.Month, d int) string {
		return time.Date(year, month, d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	term := a.id("/terms", root, obj{"name": "Spring", "starts_on": day(1, 10), "ends_on": day(5, 20)})
	a.want(http.StatusConflict, http.MethodPost, "/terms", root, obj{"name": "Clash", "starts_on": day(5, 20), "ends_on": day(8, 1)})
	a.want(http.StatusBadRequest, http.MethodPost, "/terms", root, obj{"name": "Backwards", "starts_on": day(9, 2), "ends_on": day(9, 1)})
	a.id("/terms/"+itoa(term)+"/events", root, obj{"name": "Holiday", "kind": "holiday", "date": day(3, 1)})
	a.want(http.StatusBadRequest, http.MethodPost, "/terms/"+itoa(term)+"/events", root, obj{"name": "Late", "kind": "event", "date": day(12, 1)})

	// Schools, program levels, sessions and enrolment.
	school := a.id("/schools", root, obj{"name": "Applied Sciences", "code": "sas"})
	a.want(http.StatusForbidden, http.MethodPost, "/schools", teacher, obj{"name": "X", "code": "XX"})
	a.want(http.StatusOK, http.MethodPatch, "/departments/"+itoa(department), root, obj{"name": "Computing", "code": "CSE", "school_id": school})
	a.want(http.StatusConflict, http.MethodDelete, "/schools/"+itoa(school), root, nil)
	a.id("/departments", root, obj{"name": "Languages", "code": "IML", "kind": "institute"})
	a.want(http.StatusBadRequest, http.MethodPost, "/sections", root, obj{"program_id": program, "name": "B", "semester": 9, "student_count": 5})
	// The same section name belongs to each batch.
	other := a.id("/sections", root, obj{"program_id": program, "name": "A", "semester": 3, "student_count": 30, "session": "2024-25"})
	a.want(http.StatusConflict, http.MethodPatch, "/programs/"+itoa(program), root, obj{"department_id": department, "name": "BSc", "code": "BSC", "semesters": 2})
	enrolment := obj{"registration_no": "2026331001", "section_id": section}
	a.want(http.StatusForbidden, http.MethodPut, "/students/"+studentID, hod, enrolment)
	a.want(http.StatusNotFound, http.MethodPut, "/students/"+teacherID, root, enrolment)
	a.want(http.StatusNoContent, http.MethodPut, "/students/"+studentID, root, enrolment)
	elsewhereID, elsewhere := user("elsewhere@example.com", "student")
	a.want(http.StatusConflict, http.MethodPut, "/students/"+elsewhereID, root, enrolment)
	a.want(http.StatusNoContent, http.MethodPut, "/students/"+elsewhereID, root, obj{"registration_no": "2024331002", "section_id": other})
	if data(a.want(http.StatusOK, http.MethodGet, "/me/enrolment", student, nil))["registration_no"] != "2026331001" {
		t.Fatal("student cannot see their enrolment")
	}
	if a.want(http.StatusOK, http.MethodGet, "/me/enrolment", teacher, nil)["data"] != nil || a.count("/students", hod) != 2 {
		t.Fatal("unexpected enrolments")
	}
	a.want(http.StatusForbidden, http.MethodGet, "/students", student, nil)

	// Workload limit and availability.
	a.want(http.StatusNoContent, http.MethodPut, "/faculty/"+teacherID+"/workload", hod, obj{"max_weekly_sessions": 2})
	offering := obj{"course_id": course, "section_id": section, "faculty_id": teacherID, "term_id": term, "weekly_sessions": 3}
	a.want(http.StatusConflict, http.MethodPost, "/offerings", hod, offering)
	offering["weekly_sessions"] = 2
	offeringID := a.id("/offerings", hod, offering)
	availability := "/faculty/" + teacherID + "/availability"
	// Available only Monday and Tuesday mornings.
	a.id(availability, teacher, obj{"weekday": 1, "start_minute": 480, "end_minute": 720})
	a.id(availability, teacher, obj{"weekday": 2, "start_minute": 480, "end_minute": 720})
	a.want(http.StatusConflict, http.MethodPost, availability, teacher, obj{"weekday": 1, "start_minute": 600, "end_minute": 660})
	a.want(http.StatusForbidden, http.MethodGet, availability, student, nil)
	a.want(http.StatusForbidden, http.MethodGet, "/faculty", teacher, nil)

	// Soft preferences: only the teacher or a scheduler may set them.
	preferences := "/faculty/" + teacherID + "/preferences"
	if a.want(http.StatusOK, http.MethodGet, preferences, teacher, nil)["data"] != nil {
		t.Fatal("a teacher without preferences should get null")
	}
	a.want(http.StatusBadRequest, http.MethodPut, preferences, teacher, obj{"preferred_start": 600})
	a.want(http.StatusBadRequest, http.MethodPut, preferences, teacher, obj{"preferred_weekdays": []int{8}})
	a.want(http.StatusForbidden, http.MethodPut, preferences, student, obj{"preferred_weekdays": []int{1}})
	saved := data(a.want(http.StatusOK, http.MethodPut, preferences, teacher, obj{"preferred_weekdays": []int{2}, "preferred_start": 480, "preferred_end": 600, "weight": 3}))
	if saved["weight"].(float64) != 3 || len(saved["preferred_weekdays"].([]any)) != 1 {
		t.Fatalf("preferences not saved: %v", saved)
	}

	// Generation from the term's data respects rooms and availability.
	room := a.id("/facilities", root, obj{"code": "R-1", "name": "Room 1", "capacity": 40})
	small := a.id("/facilities", root, obj{"code": "R-2", "name": "Cupboard", "capacity": 2})
	grid := obj{"days": []int{1, 2, 3}, "periods": []obj{{"start": 540, "end": 600}, {"start": 840, "end": 900}}}
	queued := data(a.want(http.StatusAccepted, http.MethodPost, "/terms/"+itoa(term)+"/generate", hod, grid))
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var stored []byte
	if err := pool.QueryRow(context.Background(), `SELECT request FROM schedule_jobs WHERE id = $1`, int64(queued["id"].(float64))).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stored), `"preferred_weekdays": [2]`) || !strings.Contains(string(stored), `"weight": 3`) {
		t.Fatalf("the term's job request lacks the teacher's preferences: %s", stored)
	}
	if _, err := worker.New(pool, worker.Config{}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	job := data(a.want(http.StatusOK, http.MethodGet, "/schedules/jobs/"+itoa(int(queued["id"].(float64))), hod, nil))
	if job["status"] != "completed" {
		t.Fatalf("job: %v", job)
	}
	for _, item := range job["result"].(obj)["assignments"].([]any) {
		slot := item.(obj)["slot"].(obj)
		if slot["weekday"].(float64) > 2 || slot["start"].(float64) != 540 || int(slot["room_id"].(float64)) != room {
			t.Fatalf("session outside availability or in a small room: %v", slot)
		}
	}
	draft := a.id("/timetables", hod, obj{"job_id": queued["id"]})
	a.want(http.StatusOK, http.MethodPost, "/timetables/"+itoa(draft)+"/approve", root, obj{})
	// A booking made earlier on a class's weekly time blocks publishing
	// until it is moved: the first Monday and Tuesday of the term, 09:00.
	monday := time.Date(year, 1, 10, 9, 0, 0, 0, time.UTC)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	var early []int
	for _, at := range []time.Time{monday, monday.AddDate(0, 0, 1)} {
		early = append(early, a.id("/facilities/"+itoa(room)+"/reservations", root, obj{"starts_at": at, "ends_at": at.Add(time.Hour), "purpose": "Workshop"}))
	}
	if msg := a.want(http.StatusConflict, http.MethodPost, "/timetables/"+itoa(draft)+"/publish", root, obj{})["error"]; !strings.Contains(fmt.Sprint(msg), "R-1") {
		t.Fatalf("publish should name the clashing booking: %v", msg)
	}
	for _, id := range early {
		a.want(http.StatusNoContent, http.MethodDelete, "/reservations/"+itoa(id), root, nil)
	}
	a.want(http.StatusOK, http.MethodPost, "/timetables/"+itoa(draft)+"/publish", root, obj{})
	// An exam may not take a room during a class, nor sit the section
	// during one of its classes, in any room.
	big := a.id("/facilities", root, obj{"code": "H-1", "name": "Exam hall", "capacity": 200})
	for _, at := range []time.Time{monday.AddDate(0, 0, 7), monday.AddDate(0, 0, 8)} {
		a.want(http.StatusConflict, http.MethodPost, "/exams", hod, obj{"offering_id": offeringID, "facility_id": big, "starts_at": at, "ends_at": at.Add(time.Hour)})
	}
	if a.count("/notifications", teacher) != 1 {
		t.Fatal("teacher was not told about the timetable")
	}
	if a.count("/notifications", student) != 1 || a.count("/notifications", elsewhere) != 0 {
		t.Fatal("only the timetable's students should be told")
	}

	// Exams.
	start := time.Date(year, 5, 1, 9, 0, 0, 0, time.UTC)
	exam := obj{"offering_id": offeringID, "facility_id": small, "starts_at": start, "ends_at": start.Add(2 * time.Hour)}
	a.want(http.StatusConflict, http.MethodPost, "/exams", hod, exam) // too small
	exam["facility_id"] = room
	examID := a.id("/exams", hod, exam)
	a.want(http.StatusConflict, http.MethodPost, "/exams", hod, exam) // room and section taken
	if a.count("/exams", student) != 0 || a.count("/exams", hod) != 1 {
		t.Fatal("drafts must be hidden from students")
	}
	bookings := "/facilities/" + itoa(room) + "/reservations?from=" + start.Format(time.RFC3339)
	list := a.want(http.StatusOK, http.MethodGet, bookings, root, nil)["data"].([]any)
	held := int(list[0].(obj)["id"].(float64))
	a.want(http.StatusConflict, http.MethodDelete, "/reservations/"+itoa(held), root, nil)
	a.want(http.StatusForbidden, http.MethodPost, "/exams/"+itoa(examID)+"/publish", hod, nil)
	a.want(http.StatusNoContent, http.MethodPost, "/exams/"+itoa(examID)+"/publish", root, nil)
	if a.count("/exams", student) != 1 || a.count("/notifications", student) != 2 || a.count("/notifications", elsewhere) != 0 {
		t.Fatal("published exam not visible or not announced")
	}
	a.want(http.StatusForbidden, http.MethodPost, "/exams/"+itoa(examID)+"/cancel", hod, nil)
	a.want(http.StatusNoContent, http.MethodPost, "/exams/"+itoa(examID)+"/cancel", root, nil)
	if a.count(bookings, root) != 0 {
		t.Fatal("cancelling an exam should free the room")
	}

	// A manager cancelling someone's booking tells them.
	booking := a.id("/facilities/"+itoa(room)+"/reservations", teacher, obj{"starts_at": start, "ends_at": start.Add(time.Hour), "purpose": "Club"})
	a.want(http.StatusNoContent, http.MethodDelete, "/reservations/"+itoa(booking), keeper, nil)

	// Rooms can be edited and switched off.
	a.want(http.StatusOK, http.MethodPatch, "/facilities/"+itoa(small), keeper, obj{"code": "R-2", "name": "Store", "capacity": 3, "is_active": false})
	a.want(http.StatusForbidden, http.MethodPatch, "/facilities/"+itoa(small), teacher, obj{"code": "R-2", "name": "x", "capacity": 3, "is_active": true})

	// Equipment.
	item := a.id("/equipment", keeper, obj{"asset_tag": "pr-1", "name": "Projector", "category": "AV"})
	a.want(http.StatusForbidden, http.MethodPost, "/equipment", teacher, obj{"asset_tag": "x", "name": "x", "category": "x"})
	checkout := obj{"borrower_email": "teacher@example.com", "due_at": time.Now().Add(48 * time.Hour)}
	loan := data(a.want(http.StatusOK, http.MethodPost, "/equipment/"+itoa(item)+"/checkout", keeper, checkout))
	a.want(http.StatusConflict, http.MethodPost, "/equipment/"+itoa(item)+"/checkout", keeper, checkout)
	a.want(http.StatusConflict, http.MethodPost, "/equipment/"+itoa(item)+"/state", keeper, obj{"state": "retired"})
	seen := a.want(http.StatusOK, http.MethodGet, "/equipment", student, nil)["data"].([]any)[0].(obj)
	if seen["borrower_id"] != "" || seen["borrower_name"] != nil {
		t.Fatalf("borrower leaked to a student: %v", seen)
	}
	if a.count("/loans", teacher) != 1 || a.count("/loans", student) != 0 {
		t.Fatal("loans must be private")
	}
	returning := "/loans/" + itoa(int(loan["id"].(float64))) + "/return"
	a.want(http.StatusOK, http.MethodPost, returning, keeper, nil)
	a.want(http.StatusConflict, http.MethodPost, returning, keeper, nil)

	// Maintenance.
	request := a.id("/maintenance", student, obj{"facility_id": room, "title": "Light", "description": "Broken", "priority": "low"})
	step := func(name string) string { return "/maintenance/" + itoa(request) + "/" + name }
	a.want(http.StatusForbidden, http.MethodPost, step("assign"), student, obj{"assignee_email": "teacher@example.com"})
	a.want(http.StatusConflict, http.MethodPost, step("close"), keeper, nil)
	a.want(http.StatusNoContent, http.MethodPost, step("assign"), keeper, obj{"assignee_email": "teacher@example.com"})
	a.want(http.StatusNoContent, http.MethodPost, step("start"), teacher, nil)
	a.want(http.StatusBadRequest, http.MethodPost, step("resolve"), teacher, obj{})
	a.want(http.StatusNoContent, http.MethodPost, step("resolve"), teacher, obj{"resolution": "Replaced"})
	a.want(http.StatusForbidden, http.MethodPost, step("close"), teacher, nil)
	a.want(http.StatusNoContent, http.MethodPost, step("close"), keeper, nil)
	_, outsider := user("outsider@example.com", "student")
	if a.count("/maintenance", outsider) != 0 || a.count("/maintenance", student) != 1 {
		t.Fatal("maintenance requests must be private")
	}

	// Notifications belong to their user.
	sent := data(a.want(http.StatusCreated, http.MethodPost, "/announcements", root, obj{"title": "Hi", "message": "All", "role": ""}))
	if sent["recipients"].(float64) < 5 {
		t.Fatalf("announcement: %v", sent)
	}
	first := a.want(http.StatusOK, http.MethodGet, "/notifications", outsider, nil)["data"].([]any)[0].(obj)
	one := "/notifications/" + itoa(int(first["id"].(float64)))
	a.want(http.StatusNotFound, http.MethodPost, one+"/read", teacher, nil)
	a.want(http.StatusNoContent, http.MethodPost, one+"/read", outsider, nil)
	if data(a.want(http.StatusOK, http.MethodGet, "/notifications/unread-count", outsider, nil))["unread"] != float64(0) {
		t.Fatal("unread count")
	}
	a.want(http.StatusNoContent, http.MethodDelete, one, outsider, nil)

	// Reports and audit.
	report := "/reports/rooms?hours_per_day=8&from=" + day(5, 1) + "&to=" + day(5, 2)
	// One room is booked for two hours; the others have no bookings at all.
	idle := a.id("/facilities", root, obj{"code": "R-3", "name": "Idle", "capacity": 10})
	opens := time.Date(year, 5, 1, 13, 0, 0, 0, time.UTC)
	a.id("/facilities/"+itoa(room)+"/reservations", teacher, obj{"starts_at": opens, "ends_at": opens.Add(2 * time.Hour), "purpose": "Seminar"})
	booked := map[int]float64{room: 2, idle: 0, big: 0}
	rows := a.want(http.StatusOK, http.MethodGet, report, hod, nil)["data"].([]any)
	if len(rows) != len(booked) {
		t.Fatalf("room report: %v", rows)
	}
	for _, item := range rows {
		row := item.(obj)
		hours := booked[int(row["id"].(float64))]
		// Two days of eight hours are available.
		if row["booked_hours"] != hours || row["utilization"] != hours/16*100 {
			t.Fatalf("room report row: %v, want %v booked hours", row, hours)
		}
	}
	a.want(http.StatusBadRequest, http.MethodGet, "/reports/rooms?from=x", hod, nil)
	a.count("/reports/workload?term_id="+itoa(term), hod)
	a.count("/reports/maintenance", keeper)
	a.want(http.StatusOK, http.MethodGet, "/reports/equipment", keeper, nil)
	a.want(http.StatusForbidden, http.MethodGet, report, student, nil)
	a.want(http.StatusForbidden, http.MethodGet, "/audit", hod, nil)
	if a.count("/audit?q=departments", root) == 0 {
		t.Fatal("changes were not audited")
	}

	// Passwords: a change or reset ends existing sessions.
	a.want(http.StatusBadRequest, http.MethodPost, "/auth/password", teacher, obj{"current_password": "wrong-one", "new_password": "another-pass"})
	a.want(http.StatusNoContent, http.MethodPost, "/auth/password", teacher, obj{"current_password": "test-password", "new_password": "another-pass"})
	a.want(http.StatusUnauthorized, http.MethodGet, "/auth/me", teacher, nil)
	a.login("teacher@example.com", "another-pass")
	a.want(http.StatusForbidden, http.MethodPost, "/users/"+teacherID+"/password", hod, obj{"password": "reset-password"})
	a.want(http.StatusNoContent, http.MethodPost, "/users/"+teacherID+"/password", root, obj{"password": "reset-password"})
	a.login("teacher@example.com", "reset-password")

	// Logouts and lockouts survive a restart.
	a.want(http.StatusNoContent, http.MethodPost, "/auth/logout", student, nil)
	for range 5 {
		a.want(http.StatusUnauthorized, http.MethodPost, "/auth/login", "", obj{"email": "outsider@example.com", "password": "nope-nope"})
	}
	restarted := api{client: newClientWith(t, url), t: t}
	restarted.want(http.StatusUnauthorized, http.MethodGet, "/auth/me", student, nil)
	restarted.want(http.StatusTooManyRequests, http.MethodPost, "/auth/login", "", obj{"email": "outsider@example.com", "password": "test-password"})
}
