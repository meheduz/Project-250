package worker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/jobs"
	"campusflow/services/scheduler/solver"
	"campusflow/services/scheduler/worker/queuedb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testDB returns a pool on a fresh database with the repository migrations
// applied, or skips when CAMPUSFLOW_TEST_DATABASE_URL is not set.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := os.Getenv("CAMPUSFLOW_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("CAMPUSFLOW_TEST_DATABASE_URL is not set; skipping PostgreSQL test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	name := "campusflow_worker_" + hex.EncodeToString(buf)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(adminURL)
	parsed.Path = "/" + name
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})

	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations")
	files, _ := filepath.Glob(filepath.Join(dir, "*.sql"))
	sort.Strings(files)
	for _, path := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply %s: %v", filepath.Base(path), err)
		}
	}
	return pool
}

type testQueue struct {
	t    *testing.T
	pool *pgxpool.Pool
	user string
}

func newQueue(t *testing.T) testQueue {
	t.Helper()
	pool := testDB(t)
	var user string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, full_name, role_id, password_hash)
		 VALUES ('hod@example.com', 'HOD', (SELECT id FROM roles WHERE name = 'hod'), 'x') RETURNING id::text`).Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	return testQueue{t: t, pool: pool, user: user}
}

func (q testQueue) add(request any) int64 {
	q.t.Helper()
	body, _ := json.Marshal(request)
	var id int64
	if err := q.pool.QueryRow(context.Background(),
		"INSERT INTO schedule_jobs (term_id, requested_by, request) VALUES (1, $1, $2) RETURNING id", q.user, body).Scan(&id); err != nil {
		q.t.Fatal(err)
	}
	return id
}

type stored struct {
	Status   string
	Error    string
	Attempts int
	Result   *solver.Result
}

func (q testQueue) get(id int64) stored {
	q.t.Helper()
	var s stored
	var errText *string
	var result []byte
	if err := q.pool.QueryRow(context.Background(),
		"SELECT status, error, attempts, result FROM schedule_jobs WHERE id = $1", id).Scan(&s.Status, &errText, &s.Attempts, &result); err != nil {
		q.t.Fatal(err)
	}
	if errText != nil {
		s.Error = *errText
	}
	if result != nil {
		s.Result = &solver.Result{}
		if err := json.Unmarshal(result, s.Result); err != nil {
			q.t.Fatal(err)
		}
	}
	return s
}

func solvable() jobs.Request {
	return jobs.Request{
		TermID: 1,
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 2},
			{ID: 2, FacultyID: "f2", SectionID: 1, RequiredSlots: 2},
		},
		Slots: solver.CandidateSlots(3, 2, 1),
	}
}

// hard is impossible and slow to prove impossible.
func hard() jobs.Request {
	var offerings []domain.Offering
	for i := int64(1); i <= 12; i++ {
		offerings = append(offerings, domain.Offering{ID: i, FacultyID: "f" + string(rune('a'+i)), SectionID: 1, RequiredSlots: 1})
	}
	return jobs.Request{TermID: 1, Offerings: offerings, Slots: solver.CandidateSlots(1, 11, 1)}
}

func TestCompletesJob(t *testing.T) {
	q := newQueue(t)
	id := q.add(solvable())
	processed, err := New(q.pool, Config{}).RunOnce(context.Background())
	if err != nil || !processed {
		t.Fatalf("run: %v %v", processed, err)
	}
	job := q.get(id)
	if job.Status != "completed" || job.Attempts != 1 || job.Result == nil || len(job.Result.Assignments) != 4 {
		t.Fatalf("unexpected job: %+v", job)
	}
	if processed, _ := New(q.pool, Config{}).RunOnce(context.Background()); processed {
		t.Fatal("a completed job must not be claimed again")
	}
}

func TestFailures(t *testing.T) {
	q := newQueue(t)
	impossible := solvable()
	impossible.Slots = solver.CandidateSlots(1, 1, 1)
	cases := []struct {
		name    string
		request any
		timeout time.Duration
		want    string
	}{
		{"no solution", impossible, 0, "no timetable satisfies every rule"},
		{"invalid request", map[string]any{"term_id": 1, "offerings": []any{}, "slots": []any{}}, 0, "offerings and slots are required"},
		{"time limit", hard(), 50 * time.Millisecond, "time limit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := q.add(tc.request)
			if _, err := New(q.pool, Config{JobTimeout: tc.timeout}).RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			job := q.get(id)
			if job.Status != "failed" || !strings.Contains(job.Error, tc.want) || job.Result != nil {
				t.Fatalf("unexpected job: %+v", job)
			}
		})
	}
}

func TestExpiredLeaseIsReclaimedAndStaleWorkerLoses(t *testing.T) {
	q := newQueue(t)
	id := q.add(solvable())
	ctx := context.Background()
	queries := queuedb.New(q.pool)

	// A worker claims the job with a lease that has already run out, as if it
	// had hung or died.
	stale, err := queries.ClaimJob(ctx, -1)
	if err != nil || stale.ID != id {
		t.Fatalf("claim: %+v %v", stale, err)
	}
	// Another worker takes the job over and finishes it.
	if _, err := New(q.pool, Config{}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job := q.get(id)
	if job.Status != "completed" || job.Attempts != 2 {
		t.Fatalf("job should be completed by the second worker: %+v", job)
	}
	// The stale worker's late write is ignored.
	rows, err := queries.FailJob(ctx, queuedb.FailJobParams{ID: id, Attempts: stale.Attempts, Error: pgText("late")})
	if err != nil || rows != 0 {
		t.Fatalf("stale write should change nothing: %d %v", rows, err)
	}
	if job := q.get(id); job.Status != "completed" {
		t.Fatalf("stale worker overwrote the result: %+v", job)
	}
}

func TestJobIsAbandonedAfterMaxAttempts(t *testing.T) {
	q := newQueue(t)
	id := q.add(solvable())
	ctx := context.Background()
	queries := queuedb.New(q.pool)
	for i := 0; i < 3; i++ {
		if _, err := queries.ClaimJob(ctx, -1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(q.pool, Config{MaxAttempts: 3}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job := q.get(id)
	if job.Status != "failed" || !strings.Contains(job.Error, "abandoned after 3 attempts") {
		t.Fatalf("unexpected job: %+v", job)
	}
}

func TestShutdownReleasesJob(t *testing.T) {
	q := newQueue(t)
	id := q.add(hard())
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := New(q.pool, Config{JobTimeout: time.Minute}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if job := q.get(id); job.Status != "queued" || job.Error != "" {
		t.Fatalf("job should be back in the queue: %+v", job)
	}
}

func TestConcurrentWorkersRunEachJobOnce(t *testing.T) {
	q := newQueue(t)
	var ids []int64
	for i := 0; i < 12; i++ {
		ids = append(ids, q.add(solvable()))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = New(q.pool, Config{PollInterval: 10 * time.Millisecond}).Run(ctx)
		}()
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var pending int
		_ = q.pool.QueryRow(context.Background(), "SELECT count(*) FROM schedule_jobs WHERE status <> 'completed'").Scan(&pending)
		if pending == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d jobs still not completed", pending)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	wg.Wait()
	for _, id := range ids {
		if job := q.get(id); job.Attempts != 1 {
			t.Fatalf("job %d ran %d times", id, job.Attempts)
		}
	}
}
