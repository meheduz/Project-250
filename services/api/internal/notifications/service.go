package notifications

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("notification not found")
var ErrInvalid = errors.New("notification is invalid")

type Kind string

const (
	KindSchedule     Kind = "schedule"
	KindExam         Kind = "exam"
	KindReservation  Kind = "reservation"
	KindMaintenance  Kind = "maintenance"
	KindAnnouncement Kind = "announcement"
)

type Notification struct {
	ID        int64     `json:"id"`
	UserID    string    `json:"user_id"`
	Kind      Kind      `json:"kind"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}
type Service struct {
	mu    sync.RWMutex
	next  int64
	items map[int64]Notification
}

func NewService() *Service { return &Service{items: map[int64]Notification{}} }
func validKind(kind Kind) bool {
	switch kind {
	case KindSchedule, KindExam, KindReservation, KindMaintenance, KindAnnouncement:
		return true
	}
	return false
}
func (s *Service) Create(_ context.Context, userID string, kind Kind, title, message string) (Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	userID, title, message = strings.TrimSpace(userID), strings.TrimSpace(title), strings.TrimSpace(message)
	if userID == "" || !validKind(kind) || title == "" || message == "" {
		return Notification{}, ErrInvalid
	}
	s.next++
	item := Notification{ID: s.next, UserID: userID, Kind: kind, Title: title, Message: message, CreatedAt: time.Now().UTC()}
	s.items[item.ID] = item
	return item, nil
}
func (s *Service) Get(_ context.Context, userID string, id int64) (Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[id]
	if !ok || item.UserID != userID {
		return Notification{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) List(_ context.Context, userID string, unreadOnly bool) []Notification {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Notification{}
	for _, item := range s.items {
		if item.UserID == userID && (!unreadOnly || !item.Read) {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) MarkRead(_ context.Context, userID string, id int64) (Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[id]
	if !ok || item.UserID != userID {
		return Notification{}, ErrNotFound
	}
	item.Read = true
	s.items[id] = item
	return item, nil
}
func (s *Service) MarkAllRead(_ context.Context, userID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, item := range s.items {
		if item.UserID == userID && !item.Read {
			item.Read = true
			s.items[id] = item
			count++
		}
	}
	return count
}
func (s *Service) UnreadCount(userID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, item := range s.items {
		if item.UserID == userID && !item.Read {
			count++
		}
	}
	return count
}
func (s *Service) Delete(_ context.Context, userID string, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[id]
	if !ok || item.UserID != userID {
		return ErrNotFound
	}
	delete(s.items, id)
	return nil
}
