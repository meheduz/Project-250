package facilities

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("facility record not found")
var ErrDuplicate = errors.New("facility code already exists")
var ErrInvalid = errors.New("facility record is invalid")
var ErrConflict = errors.New("facility reservation conflicts with an existing reservation")

type Facility struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	Capacity   int    `json:"capacity"`
	Laboratory bool   `json:"is_laboratory"`
	Active     bool   `json:"is_active"`
}
type Reservation struct {
	ID         int64     `json:"id"`
	FacilityID int64     `json:"facility_id"`
	ReservedBy string    `json:"reserved_by"`
	StartsAt   time.Time `json:"starts_at"`
	EndsAt     time.Time `json:"ends_at"`
	Purpose    string    `json:"purpose"`
}
type Input struct {
	Name       string
	Code       string
	Capacity   int
	Laboratory bool
}

type Service struct {
	mu           sync.RWMutex
	next         int64
	facilities   map[int64]Facility
	reservations map[int64]Reservation
}

func NewService() *Service {
	return &Service{facilities: map[int64]Facility{}, reservations: map[int64]Reservation{}}
}
func (s *Service) nextID() int64     { s.next++; return s.next }
func normalized(value string) string { return strings.TrimSpace(value) }

func (s *Service) Create(_ context.Context, input Input) (Facility, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	input.Name, input.Code = normalized(input.Name), strings.ToUpper(normalized(input.Code))
	if input.Name == "" || len(input.Code) < 2 || input.Capacity <= 0 {
		return Facility{}, ErrInvalid
	}
	for _, item := range s.facilities {
		if item.Code == input.Code {
			return Facility{}, ErrDuplicate
		}
	}
	item := Facility{ID: s.nextID(), Name: input.Name, Code: input.Code, Capacity: input.Capacity, Laboratory: input.Laboratory, Active: true}
	s.facilities[item.ID] = item
	return item, nil
}
func (s *Service) Get(_ context.Context, id int64) (Facility, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.facilities[id]
	if !ok {
		return Facility{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) List(_ context.Context) []Facility {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Facility, 0, len(s.facilities))
	for _, item := range s.facilities {
		result = append(result, item)
	}
	return result
}
func (s *Service) Update(_ context.Context, id int64, input Input) (Facility, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.facilities[id]
	if !ok {
		return Facility{}, ErrNotFound
	}
	input.Name, input.Code = normalized(input.Name), strings.ToUpper(normalized(input.Code))
	if input.Name == "" || len(input.Code) < 2 || input.Capacity <= 0 {
		return Facility{}, ErrInvalid
	}
	for otherID, other := range s.facilities {
		if otherID != id && other.Code == input.Code {
			return Facility{}, ErrDuplicate
		}
	}
	item.Name, item.Code, item.Capacity, item.Laboratory = input.Name, input.Code, input.Capacity, input.Laboratory
	s.facilities[id] = item
	return item, nil
}
func (s *Service) Deactivate(_ context.Context, id int64) (Facility, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.facilities[id]
	if !ok {
		return Facility{}, ErrNotFound
	}
	item.Active = false
	s.facilities[id] = item
	return item, nil
}

func (s *Service) Reserve(_ context.Context, facilityID int64, user string, start, end time.Time, purpose string) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	facility, ok := s.facilities[facilityID]
	if !ok {
		return Reservation{}, ErrNotFound
	}
	if !facility.Active || user == "" || normalized(purpose) == "" || !end.After(start) {
		return Reservation{}, ErrInvalid
	}
	for _, existing := range s.reservations {
		if existing.FacilityID == facilityID && start.Before(existing.EndsAt) && existing.StartsAt.Before(end) {
			return Reservation{}, ErrConflict
		}
	}
	item := Reservation{ID: s.nextID(), FacilityID: facilityID, ReservedBy: user, StartsAt: start, EndsAt: end, Purpose: normalized(purpose)}
	s.reservations[item.ID] = item
	return item, nil
}

func (s *Service) CancelReservation(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.reservations[id]; !ok {
		return ErrNotFound
	}
	delete(s.reservations, id)
	return nil
}
func (s *Service) Reservations(_ context.Context, facilityID int64, from, to time.Time) []Reservation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Reservation{}
	for _, item := range s.reservations {
		if item.FacilityID == facilityID && item.StartsAt.Before(to) && from.Before(item.EndsAt) {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) Available(facilityID int64, start, end time.Time) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.facilities[facilityID]
	if !ok || !item.Active || !end.After(start) {
		return false
	}
	for _, reservation := range s.reservations {
		if reservation.FacilityID == facilityID && start.Before(reservation.EndsAt) && reservation.StartsAt.Before(end) {
			return false
		}
	}
	return true
}
func (s *Service) Suitable(facilityID, students int, laboratory bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.facilities[facilityID]
	return ok && item.Active && item.Capacity >= students && (!laboratory || item.Laboratory)
}
