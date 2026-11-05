package faculty

import (
	"context"
	"errors"
	"sync"
)

var ErrNotFound = errors.New("faculty member not found")
var ErrInvalid = errors.New("faculty availability is invalid")
var ErrConflict = errors.New("availability window conflicts")

type Window struct {
	ID        int64  `json:"id"`
	FacultyID string `json:"faculty_id"`
	Weekday   int    `json:"weekday"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Preferred bool   `json:"preferred"`
}
type Profile struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	DepartmentID int64    `json:"department_id"`
	MaxHours     int      `json:"max_hours"`
	Windows      []Window `json:"windows"`
}
type Service struct {
	mu       sync.RWMutex
	next     int64
	profiles map[string]Profile
	windows  map[int64]Window
}

func NewService() *Service {
	return &Service{profiles: map[string]Profile{}, windows: map[int64]Window{}}
}
func (s *Service) AddProfile(_ context.Context, id, name string, departmentID, maxHours int) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || name == "" || departmentID <= 0 || maxHours <= 0 {
		return Profile{}, ErrInvalid
	}
	item := Profile{ID: id, Name: name, DepartmentID: int64(departmentID), MaxHours: maxHours, Windows: []Window{}}
	s.profiles[id] = item
	return item, nil
}
func (s *Service) GetProfile(_ context.Context, id string) (Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.profiles[id]
	if !ok {
		return Profile{}, ErrNotFound
	}
	item.Windows = s.windowsFor(id)
	return item, nil
}
func (s *Service) windowsFor(id string) []Window {
	result := []Window{}
	for _, item := range s.windows {
		if item.FacultyID == id {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) AddAvailability(_ context.Context, facultyID string, weekday, start, end int, preferred bool) (Window, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.profiles[facultyID]; !ok {
		return Window{}, ErrNotFound
	}
	if weekday < 1 || weekday > 7 || start < 0 || end <= start {
		return Window{}, ErrInvalid
	}
	for _, item := range s.windows {
		if item.FacultyID == facultyID && item.Weekday == weekday && item.Start < end && start < item.End {
			return Window{}, ErrConflict
		}
	}
	s.next++
	item := Window{ID: s.next, FacultyID: facultyID, Weekday: weekday, Start: start, End: end, Preferred: preferred}
	s.windows[item.ID] = item
	return item, nil
}
func (s *Service) RemoveAvailability(_ context.Context, facultyID string, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.windows[id]
	if !ok || item.FacultyID != facultyID {
		return ErrNotFound
	}
	delete(s.windows, id)
	return nil
}
func (s *Service) Available(_ context.Context, facultyID string, weekday, start, end int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.windows {
		if item.FacultyID == facultyID && item.Weekday == weekday && item.Start <= start && end <= item.End {
			return true
		}
	}
	return false
}
func (s *Service) Preferred(_ context.Context, facultyID string) []Window {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Window{}
	for _, item := range s.windows {
		if item.FacultyID == facultyID && item.Preferred {
			result = append(result, item)
		}
	}
	return result
}
