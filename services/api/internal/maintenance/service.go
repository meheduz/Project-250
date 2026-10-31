package maintenance

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("maintenance request not found")
var ErrInvalid = errors.New("maintenance request is invalid")

type Status string
type Priority string

const (
	StatusOpen       Status = "open"
	StatusAssigned   Status = "assigned"
	StatusInProgress Status = "in_progress"
	StatusResolved   Status = "resolved"
	StatusClosed     Status = "closed"
)
const (
	PriorityLow      Priority = "low"
	PriorityNormal   Priority = "normal"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

type Request struct {
	ID          int64     `json:"id"`
	FacilityID  int64     `json:"facility_id"`
	Reporter    string    `json:"reporter"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    Priority  `json:"priority"`
	Status      Status    `json:"status"`
	Assignee    string    `json:"assignee,omitempty"`
	Resolution  string    `json:"resolution,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type Service struct {
	mu       sync.RWMutex
	next     int64
	requests map[int64]Request
}

func NewService() *Service { return &Service{requests: map[int64]Request{}} }
func validPriority(value Priority) bool {
	return value == PriorityLow || value == PriorityNormal || value == PriorityHigh || value == PriorityCritical
}
func (s *Service) Create(_ context.Context, facilityID int64, reporter, title, description string, priority Priority) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reporter, title, description = strings.TrimSpace(reporter), strings.TrimSpace(title), strings.TrimSpace(description)
	if facilityID <= 0 || reporter == "" || title == "" || description == "" || !validPriority(priority) {
		return Request{}, ErrInvalid
	}
	s.next++
	now := time.Now().UTC()
	item := Request{ID: s.next, FacilityID: facilityID, Reporter: reporter, Title: title, Description: description, Priority: priority, Status: StatusOpen, CreatedAt: now, UpdatedAt: now}
	s.requests[item.ID] = item
	return item, nil
}
func (s *Service) Get(_ context.Context, id int64) (Request, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) List(_ context.Context, status Status) []Request {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Request{}
	for _, item := range s.requests {
		if status == "" || item.Status == status {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) Assign(_ context.Context, id int64, assignee string) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	if strings.TrimSpace(assignee) == "" || item.Status == StatusClosed {
		return Request{}, ErrInvalid
	}
	item.Assignee, item.Status, item.UpdatedAt = strings.TrimSpace(assignee), StatusAssigned, time.Now().UTC()
	s.requests[id] = item
	return item, nil
}
func (s *Service) Start(_ context.Context, id int64) (Request, error) {
	return s.transition(id, StatusInProgress)
}
func (s *Service) Resolve(_ context.Context, id int64, resolution string) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	if strings.TrimSpace(resolution) == "" || item.Status == StatusClosed {
		return Request{}, ErrInvalid
	}
	item.Resolution, item.Status, item.UpdatedAt = strings.TrimSpace(resolution), StatusResolved, time.Now().UTC()
	s.requests[id] = item
	return item, nil
}
func (s *Service) Close(_ context.Context, id int64) (Request, error) {
	return s.transition(id, StatusClosed)
}
func (s *Service) transition(id int64, status Status) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	if status == StatusInProgress && item.Assignee == "" {
		return Request{}, ErrInvalid
	}
	item.Status, item.UpdatedAt = status, time.Now().UTC()
	s.requests[id] = item
	return item, nil
}
