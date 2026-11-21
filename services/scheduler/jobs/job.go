package jobs

import (
	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/solver"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrNotFound = errors.New("schedule job not found")
var ErrInvalid = errors.New("schedule request is invalid")
var ErrRunning = errors.New("schedule job is already running")

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type Request struct {
	TermID      int64                   `json:"term_id"`
	Offerings   []domain.Offering       `json:"offerings"`
	Slots       []domain.Slot           `json:"slots"`
	Rooms       []domain.Room           `json:"rooms,omitempty"`
	Unavailable []domain.Unavailability `json:"unavailable,omitempty"`
	Preferences []domain.Preference     `json:"preferences,omitempty"`
	Limits      []domain.Workload       `json:"limits,omitempty"`
}

// Size limits keep one request from tying up a worker or the database.
const (
	MaxOfferings   = 2000
	MaxSlots       = 10000
	MaxRooms       = 2000
	MaxUnavailable = 10000
)

// SolverRequest is the part of the request the solver needs.
func (r Request) SolverRequest() solver.Request { return r.solverRequest() }

func (r Request) solverRequest() solver.Request {
	return solver.Request{Offerings: r.Offerings, Slots: r.Slots, Rooms: r.Rooms, Unavailable: r.Unavailable, Preferences: r.Preferences, Limits: r.Limits}
}

type Job struct {
	ID         int64
	Request    Request
	Status     Status
	Result     solver.Result
	Error      string
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
}
type Store struct {
	mu   sync.RWMutex
	next int64
	jobs map[int64]Job
}

func NewStore() *Store { return &Store{jobs: map[int64]Job{}} }
func (s *Store) Create(request Request) (Job, error) {
	if request.TermID <= 0 || len(request.Offerings) == 0 || len(request.Slots) == 0 {
		return Job{}, ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	item := Job{ID: s.next, Request: request, Status: StatusQueued, CreatedAt: time.Now().UTC()}
	s.jobs[item.ID] = item
	return item, nil
}
func (s *Store) Get(id int64) (Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return item, nil
}
func (s *Store) Start(id int64) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	if item.Status == StatusRunning {
		return Job{}, ErrRunning
	}
	now := time.Now().UTC()
	item.Status, item.StartedAt = StatusRunning, &now
	s.jobs[id] = item
	return item, nil
}
func (s *Store) Complete(id int64, result solver.Result, runErr error) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	now := time.Now().UTC()
	item.FinishedAt = &now
	item.Result = result
	if runErr != nil {
		item.Status, item.Error = StatusFailed, runErr.Error()
	} else {
		item.Status = StatusCompleted
	}
	s.jobs[id] = item
	return item, nil
}
func (s *Store) List() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Job, 0, len(s.jobs))
	for _, item := range s.jobs {
		result = append(result, item)
	}
	return result
}

type Service struct{ store *Store }

func NewService(store *Store) *Service { return &Service{store: store} }
func (s *Service) Queue(request Request) (Job, error) {
	if err := ValidateRequest(request); err != nil {
		return Job{}, err
	}
	return s.store.Create(request)
}

// ValidateRequest checks a request's shape and size without solving it, so
// it is cheap enough to call while handling an HTTP request.
func ValidateRequest(request Request) error {
	if request.TermID <= 0 {
		return fmt.Errorf("%w: term_id is required", ErrInvalid)
	}
	if len(request.Offerings) == 0 || len(request.Slots) == 0 {
		return fmt.Errorf("%w: offerings and slots are required", ErrInvalid)
	}
	if len(request.Offerings) > MaxOfferings || len(request.Slots) > MaxSlots ||
		len(request.Rooms) > MaxRooms || len(request.Unavailable) > MaxUnavailable || len(request.Limits) > MaxOfferings {
		return fmt.Errorf("%w: request is too large", ErrInvalid)
	}
	if err := solver.ValidateRequest(request.solverRequest()); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := CheckOfferingDuplicates(request.Offerings); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := CheckSlotDuplicates(request.Slots); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}
func (s *Service) Run(ctx context.Context, id int64) (Job, error) {
	item, err := s.store.Start(id)
	if err != nil {
		return Job{}, err
	}
	select {
	case <-ctx.Done():
		return s.store.Complete(id, solver.Result{}, ctx.Err())
	default:
	}
	result, runErr := solver.GenerateValidated(item.Request.solverRequest())
	return s.store.Complete(id, result, runErr)
}
func (s *Service) Get(id int64) (Job, error) { return s.store.Get(id) }
func (s *Service) List() []Job               { return s.store.List() }
