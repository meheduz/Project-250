package exams

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("examination not found")
var ErrInvalid = errors.New("examination is invalid")
var ErrConflict = errors.New("examination room allocation conflicts")

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusCancelled Status = "cancelled"
)

type Exam struct {
	ID       int64     `json:"id"`
	Course   string    `json:"course"`
	Section  string    `json:"section"`
	Room     string    `json:"room"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Capacity int       `json:"capacity"`
	Status   Status    `json:"status"`
}
type Service struct {
	mu    sync.RWMutex
	next  int64
	exams map[int64]Exam
}

func NewService() *Service { return &Service{exams: map[int64]Exam{}} }
func (s *Service) Create(_ context.Context, course, section, room string, start, end time.Time, students, capacity int) (Exam, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	course, section, room = strings.TrimSpace(course), strings.TrimSpace(section), strings.TrimSpace(room)
	if course == "" || section == "" || room == "" || !end.After(start) || students <= 0 || capacity < students {
		return Exam{}, ErrInvalid
	}
	for _, item := range s.exams {
		if item.Room == room && item.Status != StatusCancelled && start.Before(item.EndsAt) && item.StartsAt.Before(end) {
			return Exam{}, ErrConflict
		}
	}
	s.next++
	item := Exam{ID: s.next, Course: course, Section: section, Room: room, StartsAt: start, EndsAt: end, Capacity: capacity, Status: StatusDraft}
	s.exams[item.ID] = item
	return item, nil
}
func (s *Service) Get(_ context.Context, id int64) (Exam, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.exams[id]
	if !ok {
		return Exam{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) Publish(_ context.Context, id int64) (Exam, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.exams[id]
	if !ok {
		return Exam{}, ErrNotFound
	}
	if item.Status == StatusCancelled {
		return Exam{}, ErrInvalid
	}
	item.Status = StatusPublished
	s.exams[id] = item
	return item, nil
}
func (s *Service) Cancel(_ context.Context, id int64) (Exam, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.exams[id]
	if !ok {
		return Exam{}, ErrNotFound
	}
	item.Status = StatusCancelled
	s.exams[id] = item
	return item, nil
}
func (s *Service) List(_ context.Context, status Status) []Exam {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Exam{}
	for _, item := range s.exams {
		if status == "" || item.Status == status {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) AvailableRooms(_ context.Context, rooms []string, start, end time.Time) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []string{}
	for _, room := range rooms {
		available := true
		for _, item := range s.exams {
			if item.Room == room && item.Status != StatusCancelled && start.Before(item.EndsAt) && item.StartsAt.Before(end) {
				available = false
				break
			}
		}
		if available {
			result = append(result, room)
		}
	}
	return result
}
