package app

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"campusflow/services/api/internal/store/pgtest"
	"campusflow/services/scheduler/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// timetableFixture is an API on a fresh database plus the real scheduler
// worker, so jobs can be completed the way they are in production.
type timetableFixture struct {
	client
	t      *testing.T
	worker *worker.Worker
	tokens map[string]string
}

func newTimetableFixture(t *testing.T) timetableFixture {
	url := pgtest.EmptyURL(t)
	c := newClientWith(t, url)
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	root := c.login("root@example.com", "root-password")
	tokens := map[string]string{"root": root}
	for _, user := range []struct{ name, role string }{
		{"hod", "hod"}, {"admin", "department_admin"}, {"admin2", "department_admin"}, {"faculty", "faculty"},
	} {
		body := `{"email":"` + user.name + `@example.com","full_name":"` + user.name + `","role":"` + user.role + `","password":"` + user.name + `-password"}`
		if code, response := c.do(http.MethodPost, "/api/v1/users", root, body); code != http.StatusCreated {
			t.Fatalf("create %s: %d %v", user.name, code, response)
		}
		tokens[user.name] = c.login(user.name+"@example.com", user.name+"-password")
	}
	return timetableFixture{client: c, t: t, worker: worker.New(pool, worker.Config{}), tokens: tokens}
}

// completedJob queues a job as the HOD and runs the worker on it.
func (f timetableFixture) completedJob() string {
	f.t.Helper()
	id := f.queuedJob()
	if processed, err := f.worker.RunOnce(context.Background()); err != nil || !processed {
		f.t.Fatalf("worker: %v %v", processed, err)
	}
	return id
}

func (f timetableFixture) queuedJob() string {
	f.t.Helper()
	code, body := f.do(http.MethodPost, "/api/v1/schedules/jobs", f.tokens["hod"], scheduleBody)
	if code != http.StatusAccepted {
		f.t.Fatalf("queue: %d %v", code, body)
	}
	return itoa(int(data(body)["id"].(float64)))
}

// draft creates a timetable from a job and returns its path.
func (f timetableFixture) draft(job, as string) string {
	f.t.Helper()
	code, body := f.do(http.MethodPost, "/api/v1/timetables", f.tokens[as], `{"job_id":`+job+`}`)
	if code != http.StatusCreated || data(body)["status"] != "draft" {
		f.t.Fatalf("create timetable: %d %v", code, body)
	}
	return "/api/v1/timetables/" + itoa(int(data(body)["id"].(float64)))
}

func (f timetableFixture) expect(method, path, as, body string, want int) map[string]any {
	f.t.Helper()
	code, response := f.do(method, path, f.tokens[as], body)
	if code != want {
		f.t.Fatalf("%s %s as %s: expected %d, got %d %v", method, path, as, want, code, response)
	}
	return response
}

func TestTimetableReviewAndPublication(t *testing.T) {
	f := newTimetableFixture(t)

	// Only completed jobs become timetables, once each.
	f.expect(http.MethodPost, "/api/v1/timetables", "hod", `{"job_id":`+f.queuedJob()+`}`, http.StatusConflict)
	if processed, err := f.worker.RunOnce(context.Background()); err != nil || !processed {
		t.Fatalf("worker: %v %v", processed, err)
	}
	job := f.completedJob()
	f.expect(http.MethodPost, "/api/v1/timetables", "faculty", `{"job_id":`+job+`}`, http.StatusForbidden)
	f.expect(http.MethodPost, "/api/v1/timetables", "hod", `{"job_id":999999}`, http.StatusNotFound)
	first := f.draft(job, "hod")
	f.expect(http.MethodPost, "/api/v1/timetables", "hod", `{"job_id":`+job+`}`, http.StatusConflict)

	// Review needs an approver role, someone other than the draft's author,
	// a note to reject, and the right status.
	f.expect(http.MethodPost, first+"/approve", "hod", "", http.StatusForbidden) // the HOD wrote it
	f.expect(http.MethodPost, first+"/approve", "faculty", "", http.StatusForbidden)
	f.expect(http.MethodPost, first+"/reject", "admin", `{"note":"  "}`, http.StatusBadRequest)
	f.expect(http.MethodPost, first+"/publish", "admin", "", http.StatusConflict)
	approved := f.expect(http.MethodPost, first+"/approve", "admin", "", http.StatusOK)
	if data(approved)["status"] != "approved" || data(approved)["reviewed_by"] == "" {
		t.Fatalf("approve: %v", approved)
	}
	f.expect(http.MethodPost, first+"/approve", "admin", "", http.StatusConflict)
	f.expect(http.MethodPost, first+"/reject", "admin", `{"note":"late"}`, http.StatusConflict)

	// Nothing is published yet; publishing makes it visible to everyone.
	f.expect(http.MethodGet, "/api/v1/terms/1/timetable", "faculty", "", http.StatusNotFound)
	f.expect(http.MethodPost, first+"/publish", "hod", "", http.StatusForbidden)
	f.expect(http.MethodPost, first+"/publish", "admin", "", http.StatusOK)
	published := f.expect(http.MethodGet, "/api/v1/terms/1/timetable", "faculty", "", http.StatusOK)
	if sessions, _ := data(published)["sessions"].([]any); len(sessions) != 2 || data(published)["status"] != "published" {
		t.Fatalf("published timetable: %v", published)
	}
	f.expect(http.MethodGet, "/api/v1/terms/2/timetable", "faculty", "", http.StatusNotFound)
	f.expect(http.MethodGet, first, "faculty", "", http.StatusForbidden)

	// A reviewer cannot approve their own draft; a super admin can.
	own := f.draft(f.completedJob(), "admin")
	f.expect(http.MethodPost, own+"/approve", "admin", "", http.StatusForbidden)
	rootOwn := f.draft(f.completedJob(), "root")
	f.expect(http.MethodPost, rootOwn+"/approve", "root", "", http.StatusOK)

	// A rejected draft keeps its note and can never be published.
	rejected := f.expect(http.MethodPost, own+"/reject", "admin2", `{"note":"Room 1 is closed on Tuesdays"}`, http.StatusOK)
	if data(rejected)["status"] != "rejected" || data(rejected)["review_note"] != "Room 1 is closed on Tuesdays" {
		t.Fatalf("reject: %v", rejected)
	}
	f.expect(http.MethodPost, own+"/publish", "admin", "", http.StatusConflict)

	// Publishing a newer timetable archives the old one.
	f.expect(http.MethodPost, rootOwn+"/publish", "admin", "", http.StatusOK)
	if old := f.expect(http.MethodGet, first, "admin", "", http.StatusOK); data(old)["status"] != "archived" {
		t.Fatalf("previous timetable should be archived: %v", old)
	}
	current := f.expect(http.MethodGet, "/api/v1/terms/1/timetable", "faculty", "", http.StatusOK)
	if data(current)["id"] != data(f.expect(http.MethodGet, rootOwn, "admin", "", http.StatusOK))["id"] {
		t.Fatalf("wrong published timetable: %v", current)
	}

	list := f.expect(http.MethodGet, "/api/v1/timetables", "hod", "", http.StatusOK)
	items, _ := list["data"].([]any)
	if len(items) != 3 {
		t.Fatalf("list: %v", list)
	}
	for _, item := range items {
		if _, ok := item.(map[string]any)["sessions"]; ok {
			t.Fatal("list should not include sessions")
		}
		if item.(map[string]any)["session_count"] != float64(2) {
			t.Fatalf("session_count: %v", item)
		}
	}
}

func TestConcurrentReviewersOnlyOneWins(t *testing.T) {
	f := newTimetableFixture(t)
	path := f.draft(f.completedJob(), "hod")

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, reviewer := range []string{"admin", "admin2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = f.do(http.MethodPost, path+"/approve", f.tokens[reviewer], "")
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("expected one approval and one conflict, got %v", codes)
	}

	// Two timetables published for the same term at once: the term must end
	// up with exactly one published timetable.
	second := f.draft(f.completedJob(), "hod")
	f.expect(http.MethodPost, second+"/approve", "admin", "", http.StatusOK)
	for _, p := range []string{path, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.do(http.MethodPost, p+"/publish", f.tokens["admin"], "")
		}()
	}
	wg.Wait()
	published := 0
	for _, p := range []string{path, second} {
		if data(f.expect(http.MethodGet, p, "admin", "", http.StatusOK))["status"] == "published" {
			published++
		}
	}
	if published != 1 {
		t.Fatalf("expected exactly one published timetable, got %d", published)
	}
}

func TestDraftEditingAndHODApproval(t *testing.T) {
	f := newTimetableFixture(t)
	draft := f.draft(f.completedJob(), "admin")
	first := data(f.expect(http.MethodGet, draft, "admin", "", http.StatusOK))["sessions"].([]any)[0].(map[string]any)
	other := 3 - int(first["slot"].(map[string]any)["weekday"].(float64)) // the offering's other day
	move := draft + "/sessions/0"

	f.expect(http.MethodPut, move, "faculty", `{"weekday":3,"start":9,"end":10,"room_id":1}`, http.StatusForbidden)
	f.expect(http.MethodPut, move, "hod", `{"weekday":`+itoa(other)+`,"start":11,"end":12,"room_id":1}`, http.StatusConflict)
	f.expect(http.MethodPut, move, "hod", `{"weekday":9,"start":9,"end":10,"room_id":1}`, http.StatusConflict)
	f.expect(http.MethodPut, draft+"/sessions/5", "hod", `{"weekday":3,"start":9,"end":10,"room_id":1}`, http.StatusConflict)
	f.expect(http.MethodPut, draft+"/sessions/x", "hod", `{"weekday":3,"start":9,"end":10,"room_id":1}`, http.StatusBadRequest)
	moved := data(f.expect(http.MethodPut, move, "hod", `{"weekday":3,"start":9,"end":10,"room_id":1}`, http.StatusOK))
	if slot := moved["sessions"].([]any)[0].(map[string]any)["slot"].(map[string]any); slot["weekday"] != float64(3) {
		t.Fatalf("session not moved: %v", slot)
	}

	// A head of department approves another person's draft; then it is fixed.
	f.expect(http.MethodPost, draft+"/approve", "hod", "", http.StatusOK)
	f.expect(http.MethodPut, move, "hod", `{"weekday":4,"start":9,"end":10,"room_id":1}`, http.StatusConflict)
	f.expect(http.MethodPost, draft+"/publish", "hod", "", http.StatusForbidden)
	f.expect(http.MethodPost, draft+"/publish", "admin", "", http.StatusOK)
}
