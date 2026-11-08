package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// importCSV posts a CSV import as the web app does and returns the status
// and result.
func (f timetableFixture) importCSV(kind, as, csv string, dryRun bool) (int, map[string]any) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"csv": csv, "dry_run": dryRun})
	code, response := f.client.do(http.MethodPost, "/api/v1/imports/"+kind, f.tokens[as], string(body))
	result, _ := response["data"].(map[string]any)
	if result == nil {
		result = response
	}
	return code, result
}

func (f timetableFixture) mustImport(kind, csv string) {
	f.t.Helper()
	if code, result := f.importCSV(kind, "root", csv, false); code != http.StatusOK || result["saved"] != true {
		f.t.Fatalf("import %s: %d %v", kind, code, result)
	}
}

// TestImportPublishExportAndSubscribe sets up a university entirely from CSV
// files, generates and publishes its timetable, exports it, and checks that
// an imported teacher's calendar feed has their weekly class.
func TestImportPublishExportAndSubscribe(t *testing.T) {
	f := newTimetableFixture(t)

	// A dry run reports what would happen and saves nothing.
	code, result := f.importCSV("schools", "root", "code,name\nENG,School of Engineering\n", true)
	if code != http.StatusOK || result["created"] != float64(1) || result["saved"] != false {
		t.Fatalf("dry run: %d %v", code, result)
	}
	if _, result := f.importCSV("schools", "root", "code,name\nENG,School of Engineering\n", true); result["created"] != float64(1) {
		t.Fatalf("the dry run must not have saved anything: %v", result)
	}

	f.mustImport("schools", "code,name\nENG,School of Engineering\n")
	f.mustImport("departments", "code,name,school_code\nCSE,Computer Science and Engineering,ENG\n")
	f.mustImport("programs", "code,name,department_code,level,semesters\nBSCSE,BSc in CSE,CSE,undergraduate,8\n")
	f.mustImport("courses", "code,title,department_code,credits,requires_lab\nCSE101,Structured Programming,CSE,3,no\n")
	f.mustImport("sections", "program_code,session,name,semester,student_count\nBSCSE,2026-27,A,1,40\n")
	f.mustImport("rooms", "code,name,capacity,is_laboratory\nA-101,Room A-101,60,no\n")

	// Re-importing updates instead of duplicating.
	if _, result := f.importCSV("rooms", "root", "code,name,capacity\nA-101,Room A-101 (renovated),60\n", false); result["updated"] != float64(1) || result["created"] != float64(0) {
		t.Fatalf("re-import should update: %v", result)
	}

	// One bad row rejects the whole file, with the line number.
	code, result = f.importCSV("people", "root", "email,full_name,role,department_code,max_weekly_sessions,registration_no,program_code,session,section\n"+
		"rahman@example.com,Dr Rahman,faculty,CSE,12,,,,\n"+
		"student1@example.com,Student One,student,,,2026001,BSCSE,2026-27,Z\n", false)
	if code != http.StatusUnprocessableEntity || result["saved"] != false {
		t.Fatalf("bad row: %d %v", code, result)
	}
	errs := result["errors"].([]any)
	if len(errs) != 1 || errs[0].(map[string]any)["line"] != float64(3) || !strings.Contains(errs[0].(map[string]any)["message"].(string), "no section BSCSE section Z") {
		t.Fatalf("expected one error on line 3: %v", errs)
	}
	// An import never changes an existing account's role.
	if _, result := f.importCSV("people", "root", "email,full_name,role\nhod@example.com,Head,faculty\n", true); len(result["errors"].([]any)) != 1 {
		t.Fatalf("changing a role through an import must fail: %v", result)
	}
	// Only a super admin may import people; others cannot even see the type.
	if code, _ := f.importCSV("people", "admin", "email,full_name,role\nx@example.com,X,student\n", true); code != http.StatusForbidden {
		t.Fatalf("department admin importing people: expected 403, got %d", code)
	}
	f.mustImport("people", "email,full_name,role,department_code,max_weekly_sessions,registration_no,program_code,session,section\n"+
		"rahman@example.com,Dr Rahman,faculty,CSE,12,,,,\n"+
		"student1@example.com,Student One,student,,,2026001,BSCSE,2026-27,A\n")

	if code, body := f.client.do(http.MethodPost, "/api/v1/terms", f.tokens["root"], `{"name":"Spring 2027","starts_on":"2027-01-10","ends_on":"2027-05-30"}`); code != http.StatusCreated {
		t.Fatalf("create term: %d %v", code, body)
	}
	f.mustImport("offerings", "term,course_code,program_code,session,section,faculty_email,weekly_sessions\nSpring 2027,CSE101,BSCSE,2026-27,A,rahman@example.com,2\n")

	// Generate, review and publish the timetable from the imported data.
	job := f.expect(http.MethodPost, "/api/v1/terms/1/generate", "hod", `{"days":[1,2,3],"periods":[{"start":540,"end":630},{"start":660,"end":750}]}`, http.StatusAccepted)
	if processed, err := f.worker.RunOnce(context.Background()); err != nil || !processed {
		t.Fatalf("worker: %v %v", processed, err)
	}
	draft := f.expect(http.MethodPost, "/api/v1/timetables", "hod", `{"job_id":`+itoa(int(data(job)["id"].(float64)))+`}`, http.StatusCreated)
	timetable := "/api/v1/timetables/" + itoa(int(data(draft)["id"].(float64)))
	f.expect(http.MethodPost, timetable+"/approve", "admin", "", http.StatusOK)
	f.expect(http.MethodPost, timetable+"/publish", "admin", "", http.StatusOK)

	// Export: one row per weekly class, back in SIS terms.
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/exports/timetable?term_id=1", nil)
	request.Header.Set("Authorization", "Bearer "+f.tokens["hod"])
	f.client.router.ServeHTTP(response, request)
	exported := response.Body.String()
	if response.Code != http.StatusOK || strings.Count(exported, "CSE101,Structured Programming,BSCSE,2026-27,A,rahman@example.com,Dr Rahman,A-101") != 2 {
		t.Fatalf("export: %d\n%s", response.Code, exported)
	}

	// The imported teacher has no password until one is set (or SSO is used).
	var teacher string
	_, users := f.client.do(http.MethodGet, "/api/v1/users?q=rahman", f.tokens["root"], "")
	for _, item := range users["data"].([]any) {
		if user := item.(map[string]any); user["email"] == "rahman@example.com" {
			teacher = user["id"].(string)
		}
	}
	if code, _ := f.client.do(http.MethodPost, "/api/v1/auth/login", "", `{"email":"rahman@example.com","password":"!imported"}`); code != http.StatusUnauthorized {
		t.Fatalf("an imported account must not accept any password: got %d", code)
	}
	f.expect(http.MethodPost, "/api/v1/users/"+teacher+"/password", "root", `{"password":"rahman-password"}`, http.StatusNoContent)
	rahman := f.client.login("rahman@example.com", "rahman-password")

	_, link := f.client.do(http.MethodPost, "/api/v1/calendar/feed", rahman, "")
	token := data(link)["token"].(string)
	response = httptest.NewRecorder()
	f.client.router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/calendar/"+token+".ics", nil))
	feed := response.Body.String()
	if strings.Count(feed, "SUMMARY:CSE101 Structured Programming") != 2 || !strings.Contains(feed, "RRULE:FREQ=WEEKLY;UNTIL=20270530T235959Z") || !strings.Contains(feed, "LOCATION:Room A-101 (renovated)") {
		t.Fatalf("teacher's feed should have two weekly classes:\n%s", feed)
	}
}
