// Package worker claims timetable generation jobs from PostgreSQL, runs the
// solver on them and stores the outcome.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"campusflow/services/scheduler/jobs"
	"campusflow/services/scheduler/solver"
	"campusflow/services/scheduler/worker/queuedb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Config controls how a worker runs jobs.
type Config struct {
	// JobTimeout is how long the solver may run on one job.
	JobTimeout time.Duration
	// PollInterval is how long to wait when the queue is empty.
	PollInterval time.Duration
	// MaxAttempts is how many times a job is tried before it is failed, so a
	// job that crashes workers cannot be retried forever.
	MaxAttempts int
}

func (c Config) withDefaults() Config {
	if c.JobTimeout <= 0 {
		c.JobTimeout = 2 * time.Minute
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 2 * time.Second
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 3
	}
	return c
}

// lease is how long a claim lasts. It is longer than the job timeout, so a
// healthy worker always finishes first; an expired lease means the worker died.
func (c Config) lease() time.Duration { return c.JobTimeout + time.Minute }

type Worker struct {
	q      *queuedb.Queries
	config Config
	now    func() time.Time
}

func New(db queuedb.DBTX, config Config) *Worker {
	return &Worker{q: queuedb.New(db), config: config.withDefaults(), now: time.Now}
}

// Run processes jobs until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) error {
	for {
		processed, err := w.RunOnce(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			log.Printf("worker: %v", err)
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(w.config.PollInterval):
		}
	}
}

// RunOnce claims and processes at most one job. It reports whether a job
// was claimed.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	job, err := w.q.ClaimJob(ctx, w.config.lease().Seconds())
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim job: %w", err)
	}
	return true, w.process(ctx, job)
}

func (w *Worker) process(ctx context.Context, job queuedb.ClaimJobRow) error {
	// Writes use a context that survives shutdown, so the outcome is saved.
	store := context.WithoutCancel(ctx)

	if int(job.Attempts) > w.config.MaxAttempts {
		return w.fail(store, job, fmt.Sprintf("abandoned after %d attempts; the job may be crashing the worker", job.Attempts-1))
	}

	var request jobs.Request
	if err := json.Unmarshal(job.Request, &request); err != nil {
		return w.fail(store, job, "stored request is not valid JSON: "+err.Error())
	}
	if err := jobs.ValidateRequest(request); err != nil {
		return w.fail(store, job, err.Error())
	}

	started := w.now()
	runCtx, cancel := context.WithTimeout(ctx, w.config.JobTimeout)
	result, err := solver.GenerateContext(runCtx, request.SolverRequest())
	cancel()

	switch {
	case err == nil:
		body, err := json.Marshal(result)
		if err != nil {
			return w.fail(store, job, "could not encode result: "+err.Error())
		}
		rows, err := w.q.CompleteJob(store, queuedb.CompleteJobParams{ID: job.ID, Attempts: job.Attempts, Result: body})
		log.Printf("job %d: completed with %d sessions in %s", job.ID, len(result.Assignments), w.now().Sub(started).Round(time.Millisecond))
		return outcome(job, rows, err)
	case ctx.Err() != nil:
		// The worker is shutting down: hand the job back for another worker.
		rows, err := w.q.ReleaseJob(store, queuedb.ReleaseJobParams{ID: job.ID, Attempts: job.Attempts})
		log.Printf("job %d: released back to the queue on shutdown", job.ID)
		return outcome(job, rows, err)
	case errors.Is(err, solver.ErrStopped):
		return w.fail(store, job, fmt.Sprintf("no timetable found within the %s time limit", w.config.JobTimeout))
	case errors.Is(err, solver.ErrGaveUp):
		return w.fail(store, job, "the search stopped before finding a timetable or proving there is none: add rooms or periods, or relax faculty availability, and try again")
	case errors.Is(err, solver.ErrNoSolution):
		return w.fail(store, job, "no timetable satisfies every rule: add slots or rooms, or relax faculty unavailability")
	default:
		return w.fail(store, job, err.Error())
	}
}

func (w *Worker) fail(ctx context.Context, job queuedb.ClaimJobRow, message string) error {
	rows, err := w.q.FailJob(ctx, queuedb.FailJobParams{ID: job.ID, Attempts: job.Attempts, Error: pgText(message)})
	log.Printf("job %d: failed: %s", job.ID, message)
	return outcome(job, rows, err)
}

// outcome reports a save that changed nothing: another worker took the job
// over after this worker's lease ran out, and its result wins.
func outcome(job queuedb.ClaimJobRow, rows int64, err error) error {
	if err != nil {
		return fmt.Errorf("save job %d: %w", job.ID, err)
	}
	if rows == 0 {
		return fmt.Errorf("job %d: lease lost to another worker; result discarded", job.ID)
	}
	return nil
}

func pgText(value string) pgtype.Text { return pgtype.Text{String: value, Valid: true} }
