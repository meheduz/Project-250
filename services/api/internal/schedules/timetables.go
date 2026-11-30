package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/jobs"
	"campusflow/services/scheduler/solver"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReviewerRoles may publish timetables.
var ReviewerRoles = []string{"super_admin", "department_admin"}

// ApproverRoles may approve or reject drafts: the reviewers and heads of
// department, who oversee their department's schedule.
var ApproverRoles = []string{"super_admin", "department_admin", "hod"}

var (
	ErrTimetableNotFound = errors.New("timetable not found")
	ErrJobNotCompleted   = errors.New("only a completed job can become a timetable")
	ErrTimetableExists   = errors.New("this job already has a timetable")
	ErrWrongStatus       = errors.New("the timetable is not in a status that allows this")
	ErrOwnDraft          = errors.New("a timetable must be approved by someone other than its creator")
	ErrNoteRequired      = errors.New("a note is required when rejecting a timetable")
)

// Timetable is a generated timetable going through review. Sessions is left
// out of list responses.
type Timetable struct {
	ID           int64               `json:"id"`
	JobID        int64               `json:"job_id"`
	TermID       int64               `json:"term_id"`
	Status       string              `json:"status"`
	Score        int                 `json:"score"`
	SessionCount int                 `json:"session_count"`
	Sessions     []solver.Assignment `json:"sessions,omitempty"`
	CreatedBy    string              `json:"created_by"`
	ReviewedBy   string              `json:"reviewed_by,omitempty"`
	ReviewedAt   *time.Time          `json:"reviewed_at,omitempty"`
	ReviewNote   string              `json:"review_note,omitempty"`
	PublishedBy  string              `json:"published_by,omitempty"`
	PublishedAt  *time.Time          `json:"published_at,omitempty"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

func timetableFrom(row dbgen.Timetable) (Timetable, error) {
	var sessions []solver.Assignment
	if err := json.Unmarshal(row.Sessions, &sessions); err != nil {
		return Timetable{}, fmt.Errorf("decode timetable %d sessions: %w", row.ID, err)
	}
	return Timetable{
		ID: row.ID, JobID: row.JobID, TermID: row.TermID, Status: row.Status, Score: int(row.Score),
		SessionCount: len(sessions), Sessions: sessions,
		CreatedBy: uuidText(row.CreatedBy), ReviewedBy: uuidText(row.ReviewedBy), ReviewedAt: optionalTime(row.ReviewedAt),
		ReviewNote: row.ReviewNote.String, PublishedBy: uuidText(row.PublishedBy), PublishedAt: optionalTime(row.PublishedAt),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}, nil
}

func parseUser(id string) (pgtype.UUID, error) {
	var user pgtype.UUID
	if err := user.Scan(id); err != nil || !user.Valid {
		return user, fmt.Errorf("invalid user id %q", id)
	}
	return user, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// CreateTimetable turns a completed job into a draft timetable.
func (s *Service) CreateTimetable(ctx context.Context, actor string, jobID int64) (Timetable, error) {
	user, err := parseUser(actor)
	if err != nil {
		return Timetable{}, err
	}
	job, err := s.Get(ctx, jobID)
	if err != nil {
		return Timetable{}, err
	}
	if job.Status != "completed" || job.Result == nil {
		return Timetable{}, ErrJobNotCompleted
	}
	sessions, err := json.Marshal(job.Result.Assignments)
	if err != nil {
		return Timetable{}, err
	}
	row, err := s.q.CreateTimetable(ctx, dbgen.CreateTimetableParams{
		JobID: job.ID, TermID: job.TermID, Sessions: sessions, Score: int32(job.Result.Score), CreatedBy: user,
	})
	if isUniqueViolation(err) {
		return Timetable{}, ErrTimetableExists
	}
	if err != nil {
		return Timetable{}, err
	}
	return timetableFrom(row)
}

func (s *Service) GetTimetable(ctx context.Context, id int64) (Timetable, error) {
	row, err := s.q.GetTimetable(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Timetable{}, ErrTimetableNotFound
	}
	if err != nil {
		return Timetable{}, err
	}
	return timetableFrom(row)
}

// PublishedTimetable returns the timetable currently published for a term.
func (s *Service) PublishedTimetable(ctx context.Context, termID int64) (Timetable, error) {
	row, err := s.q.GetPublishedTimetable(ctx, termID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Timetable{}, ErrTimetableNotFound
	}
	if err != nil {
		return Timetable{}, err
	}
	return timetableFrom(row)
}

// ListTimetables returns timetables newest first, without their sessions.
func (s *Service) ListTimetables(ctx context.Context, limit, offset int) ([]Timetable, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.q.ListTimetables(ctx, dbgen.ListTimetablesParams{RowLimit: int32(limit), RowOffset: int32(offset)})
	if err != nil {
		return nil, err
	}
	result := make([]Timetable, 0, len(rows))
	for _, row := range rows {
		result = append(result, Timetable{
			ID: row.ID, JobID: row.JobID, TermID: row.TermID, Status: row.Status, Score: int(row.Score),
			SessionCount: int(row.SessionCount), CreatedBy: uuidText(row.CreatedBy),
			ReviewedBy: uuidText(row.ReviewedBy), ReviewedAt: optionalTime(row.ReviewedAt), ReviewNote: row.ReviewNote.String,
			PublishedBy: uuidText(row.PublishedBy), PublishedAt: optionalTime(row.PublishedAt),
			CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		})
	}
	return result, nil
}

// Review approves or rejects a draft. Only a super admin may approve a draft
// they created themselves; everyone else needs a second person.
func (s *Service) Review(ctx context.Context, actor, actorRole string, id int64, approve bool, note string) (Timetable, error) {
	user, err := parseUser(actor)
	if err != nil {
		return Timetable{}, err
	}
	note = strings.TrimSpace(note)
	if !approve && note == "" {
		return Timetable{}, ErrNoteRequired
	}
	current, err := s.GetTimetable(ctx, id)
	if err != nil {
		return Timetable{}, err
	}
	if current.Status != "draft" {
		return Timetable{}, ErrWrongStatus
	}
	if approve && current.CreatedBy == actor && actorRole != "super_admin" {
		return Timetable{}, ErrOwnDraft
	}
	status := "rejected"
	if approve {
		status = "approved"
	}
	row, err := s.q.ReviewTimetable(ctx, dbgen.ReviewTimetableParams{
		ID: id, NewStatus: status, Reviewer: user, Note: pgtype.Text{String: note, Valid: note != ""},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Someone else reviewed it between the read and the update.
		return Timetable{}, ErrWrongStatus
	}
	if err != nil {
		return Timetable{}, err
	}
	return timetableFrom(row)
}

// MoveSession moves one session of a draft to another slot after checking
// every hard rule against the request the draft was generated from, and
// recomputes the draft's score.
func (s *Service) MoveSession(ctx context.Context, id int64, index int, slot domain.Slot) (Timetable, error) {
	current, err := s.GetTimetable(ctx, id)
	if err != nil {
		return Timetable{}, err
	}
	if current.Status != "draft" {
		return Timetable{}, ErrWrongStatus
	}
	stored, err := s.q.GetScheduleJobRequest(ctx, current.JobID)
	if err != nil {
		return Timetable{}, err
	}
	var request jobs.Request
	if err := json.Unmarshal(stored, &request); err != nil {
		return Timetable{}, fmt.Errorf("decode job %d request: %w", current.JobID, err)
	}
	sessions := append([]solver.Assignment(nil), current.Sessions...)
	if err := solver.CheckMove(request.SolverRequest(), sessions, index, slot); err != nil {
		return Timetable{}, err
	}
	sessions[index].Slot = slot
	body, err := json.Marshal(sessions)
	if err != nil {
		return Timetable{}, err
	}
	row, err := s.q.UpdateDraftSessions(ctx, dbgen.UpdateDraftSessionsParams{
		ID: id, Sessions: body, Score: int32(solver.Score(request.SolverRequest(), sessions)),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Timetable{}, ErrWrongStatus
	}
	if err != nil {
		return Timetable{}, err
	}
	return timetableFrom(row)
}

// Publish makes an approved timetable the published one for its term,
// archiving the previously published timetable in the same transaction.
func (s *Service) Publish(ctx context.Context, actor string, id int64) (Timetable, error) {
	user, err := parseUser(actor)
	if err != nil {
		return Timetable{}, err
	}
	if s.db == nil {
		return Timetable{}, errors.New("publishing needs a transactional database")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Timetable{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)

	current, err := q.GetTimetable(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Timetable{}, ErrTimetableNotFound
	}
	if err != nil {
		return Timetable{}, err
	}
	if current.Status != "approved" {
		return Timetable{}, ErrWrongStatus
	}
	if err := s.checkBookings(ctx, q, id); err != nil {
		return Timetable{}, err
	}
	if _, err := q.ArchivePublishedTimetable(ctx, current.TermID); err != nil {
		return Timetable{}, err
	}
	row, err := q.PublishTimetable(ctx, dbgen.PublishTimetableParams{ID: id, Publisher: user})
	if errors.Is(err, pgx.ErrNoRows) || isUniqueViolation(err) {
		// Another publish for this timetable or term won the race.
		return Timetable{}, ErrWrongStatus
	}
	if err != nil {
		return Timetable{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		if isUniqueViolation(err) {
			return Timetable{}, ErrWrongStatus
		}
		return Timetable{}, err
	}
	s.announce(ctx, row.TermID)
	return timetableFrom(row)
}

// BookingClashError names room bookings that a timetable's classes would
// land on. They must be moved or cancelled before it is published.
type BookingClashError struct{ Bookings []string }

func (e BookingClashError) Error() string {
	return "the timetable puts classes on existing room bookings; move or cancel them first: " + strings.Join(e.Bookings, "; ")
}

func (s *Service) checkBookings(ctx context.Context, q *dbgen.Queries, id int64) error {
	zone := "UTC"
	if s.Location != nil {
		zone = s.Location.String()
	}
	rows, err := q.BookingsOverTimetable(ctx, dbgen.BookingsOverTimetableParams{TimetableID: id, Zone: zone})
	if err != nil || len(rows) == 0 {
		return err
	}
	clash := BookingClashError{}
	for _, row := range rows {
		when := row.StartsAt.Time
		if s.Location != nil {
			when = when.In(s.Location)
		}
		clash.Bookings = append(clash.Bookings, fmt.Sprintf("booking %d in %s at %s (%s)", row.ID, row.RoomCode, when.Format("Mon 2 Jan 15:04"), row.Purpose))
	}
	return clash
}

// announce tells the term's teachers and enrolled students that their timetable
// changed.
func (s *Service) announce(ctx context.Context, termID int64) {
	audience, err := s.q.TermAudience(ctx, termID)
	if err != nil {
		log.Printf("notify term %d: %v", termID, err)
		return
	}
	s.Notify.Send(ctx, "schedule", "Timetable published", publishedMessage(ctx, s.q, termID), audience...)
}

// publishedMessage names the term by its name, falling back to its number.
func publishedMessage(ctx context.Context, q *dbgen.Queries, termID int64) string {
	term := fmt.Sprintf("term %d", termID)
	if row, err := q.RoutineTerm(ctx, termID); err == nil && row.Name != "" {
		term = row.Name
	}
	return fmt.Sprintf("The timetable for %s is published. Your classes are on the Weekly routine page.", term)
}
