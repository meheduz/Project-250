package analytics

import (
	"context"
	"sort"
	"sync"
)

type RoomUsage struct {
	Room           string
	BookedHours    float64
	AvailableHours float64
}
type FacultyLoad struct {
	Faculty       string
	AssignedHours float64
	TargetHours   float64
}
type ScheduleQuality struct {
	Conflicts   int
	Published   int
	Drafts      int
	Utilization float64
}
type Report struct {
	RoomUtilization    float64
	FacultyUtilization float64
	ScheduleQuality    ScheduleQuality
	TopRooms           []string
}
type Service struct {
	mu      sync.RWMutex
	rooms   []RoomUsage
	faculty []FacultyLoad
	quality ScheduleQuality
}

func NewService() *Service { return &Service{} }
func (s *Service) SetRoomUsage(items []RoomUsage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rooms = append([]RoomUsage(nil), items...)
}
func (s *Service) SetFacultyLoad(items []FacultyLoad) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faculty = append([]FacultyLoad(nil), items...)
}
func (s *Service) SetScheduleQuality(value ScheduleQuality) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quality = value
}
func ratio(used, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return used / total * 100
}
func (s *Service) RoomUtilization(_ context.Context) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var used, total float64
	for _, item := range s.rooms {
		used += item.BookedHours
		total += item.AvailableHours
	}
	return ratio(used, total)
}
func (s *Service) FacultyUtilization(_ context.Context) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var assigned, target float64
	for _, item := range s.faculty {
		assigned += item.AssignedHours
		target += item.TargetHours
	}
	return ratio(assigned, target)
}
func (s *Service) TopUtilizedRooms(_ context.Context, limit int) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := append([]RoomUsage(nil), s.rooms...)
	sort.Slice(items, func(i, j int) bool {
		return ratio(items[i].BookedHours, items[i].AvailableHours) > ratio(items[j].BookedHours, items[j].AvailableHours)
	})
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	result := make([]string, 0, limit)
	for _, item := range items[:limit] {
		result = append(result, item.Room)
	}
	return result
}
func (s *Service) Report(_ context.Context) Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := append([]RoomUsage(nil), s.rooms...)
	sort.Slice(items, func(i, j int) bool {
		return ratio(items[i].BookedHours, items[i].AvailableHours) > ratio(items[j].BookedHours, items[j].AvailableHours)
	})
	top := []string{}
	for _, item := range items {
		top = append(top, item.Room)
	}
	return Report{RoomUtilization: roomRatio(s.rooms), FacultyUtilization: facultyRatio(s.faculty), ScheduleQuality: s.quality, TopRooms: top}
}
func roomRatio(items []RoomUsage) float64 {
	var used, total float64
	for _, item := range items {
		used += item.BookedHours
		total += item.AvailableHours
	}
	return ratio(used, total)
}
func facultyRatio(items []FacultyLoad) float64 {
	var assigned, target float64
	for _, item := range items {
		assigned += item.AssignedHours
		target += item.TargetHours
	}
	return ratio(assigned, target)
}
