// Package schedules queues timetable generation jobs for the scheduler worker
// and reports their status and results.
package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"campusflow/services/api/internal/notifications"
	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/scheduler/jobs"
	"campusflow/services/scheduler/solver"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrNotFound = errors.New("schedule job not found")

// Job is a generation job as the API reports it.
type Job struct {
	ID          int64          `json:"id"`
	TermID      int64          `json:"term_id"`
	RequestedBy string         `json:"requested_by"`
	Status      string         `json:"status"`
	Error       string         `json:"error,omitempty"`
	Attempts    int            `json:"attempts"`
	CreatedAt   time.Time      `json:"created_at"`
	StartedAt   *time.Time     `json:"started_at,omitempty"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
	Result      *solver.Result `json:"result,omitempty"`
}

// DB is a connection pool that can also start transactions.
type DB interface {
	dbgen.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Service struct {
	q  *dbgen.Queries
	db DB
	// Notify, if set, tells teachers when a timetable is published.
	Notify *notifications.Notifier
	// Location is the campus time zone the timetable's periods are in.
	Location *time.Location
}

func NewService(db DB) *Service { return &Service{q: dbgen.New(db), db: db} }

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time.UTC()
	return &t
}

func uuidText(id pgtype.UUID) string {
	value, _ := id.Value()
	text, _ := value.(string)
	return text
}

// Queue validates the request without solving it and stores it as a queued job.
func (s *Service) Queue(ctx context.Context, requestedBy string, request jobs.Request) (Job, error) {
	if err := jobs.ValidateRequest(request); err != nil {
		return Job{}, err
	}
	var user pgtype.UUID
	if err := user.Scan(requestedBy); err != nil || !user.Valid {
		return Job{}, fmt.Errorf("%w: unknown requesting user", jobs.ErrInvalid)
	}
	body, err := json.Marshal(request)
	if err != nil {
		return Job{}, err
	}
	row, err := s.q.CreateScheduleJob(ctx, dbgen.CreateScheduleJobParams{TermID: request.TermID, RequestedBy: user, Request: body})
	if err != nil {
		return Job{}, err
	}
	return Job{
		ID: row.ID, TermID: row.TermID, RequestedBy: uuidText(row.RequestedBy), Status: row.Status,
		Attempts: int(row.Attempts), CreatedAt: row.CreatedAt.Time.UTC(),
	}, nil
}

// Get returns a job, including its timetable once it has completed.
func (s *Service) Get(ctx context.Context, id int64) (Job, error) {
	row, err := s.q.GetScheduleJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	job := Job{
		ID: row.ID, TermID: row.TermID, RequestedBy: uuidText(row.RequestedBy), Status: row.Status,
		Error: row.Error.String, Attempts: int(row.Attempts), CreatedAt: row.CreatedAt.Time.UTC(),
		StartedAt: optionalTime(row.StartedAt), FinishedAt: optionalTime(row.FinishedAt),
	}
	if len(row.Result) > 0 {
		var result solver.Result
		if err := json.Unmarshal(row.Result, &result); err != nil {
			return Job{}, fmt.Errorf("decode job %d result: %w", id, err)
		}
		job.Result = &result
	}
	return job, nil
}

// List returns jobs newest first, without their results.
func (s *Service) List(ctx context.Context, limit, offset int) ([]Job, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.q.ListScheduleJobs(ctx, dbgen.ListScheduleJobsParams{RowLimit: int32(limit), RowOffset: int32(offset)})
	if err != nil {
		return nil, err
	}
	result := make([]Job, 0, len(rows))
	for _, row := range rows {
		result = append(result, Job{
			ID: row.ID, TermID: row.TermID, RequestedBy: uuidText(row.RequestedBy), Status: row.Status,
			Error: row.Error.String, Attempts: int(row.Attempts), CreatedAt: row.CreatedAt.Time.UTC(),
			StartedAt: optionalTime(row.StartedAt), FinishedAt: optionalTime(row.FinishedAt),
		})
	}
	return result, nil
}
