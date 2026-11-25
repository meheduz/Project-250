package facilities

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrNotFound = errors.New("facility record not found")
var ErrDuplicate = errors.New("facility code already exists")
var ErrInvalid = errors.New("facility record is invalid")
var ErrConflict = errors.New("facility reservation conflicts with an existing reservation")
var ErrForbidden = errors.New("not allowed to change this reservation")
var ErrExamBooking = errors.New("this booking belongs to an exam; cancel the exam instead")
var ErrPast = errors.New("a booking cannot start in the past")
var ErrDecided = errors.New("this booking is not waiting for a decision")
var ErrClassClash = errors.New("the room has a class at that time in the published timetable")

// Booking states. A pending booking holds its time like an approved one but
// waits for a facility manager or administrator.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
)

// pastGrace lets a booking that starts "now" survive clock differences and the
// time taken to send it.
const pastGrace = 5 * time.Minute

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
	Status     string    `json:"status"`
	// Set only in booking-request lists.
	FacilityName  string `json:"facility_name,omitempty"`
	FacilityCode  string `json:"facility_code,omitempty"`
	RequesterName string `json:"requester_name,omitempty"`
}
type Input struct {
	Name       string `json:"name"`
	Code       string `json:"code"`
	Capacity   int    `json:"capacity"`
	Laboratory bool   `json:"is_laboratory"`
}

type Service struct{ store Store }

// NewService keeps data in memory.
func NewService() *Service { return NewServiceWithStore(NewMemoryStore()) }

func NewServiceWithStore(store Store) *Service { return &Service{store: store} }

func normalized(value string) string { return strings.TrimSpace(value) }

func cleanInput(input Input) (Input, error) {
	input.Name, input.Code = normalized(input.Name), strings.ToUpper(normalized(input.Code))
	if input.Name == "" || len(input.Code) < 2 || input.Capacity <= 0 {
		return Input{}, ErrInvalid
	}
	return input, nil
}

func (s *Service) Create(ctx context.Context, input Input) (Facility, error) {
	input, err := cleanInput(input)
	if err != nil {
		return Facility{}, err
	}
	return s.store.CreateFacility(ctx, Facility{Name: input.Name, Code: input.Code, Capacity: input.Capacity, Laboratory: input.Laboratory, Active: true})
}

func (s *Service) Get(ctx context.Context, id int64) (Facility, error) {
	return s.store.GetFacility(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]Facility, error) { return s.store.ListFacilities(ctx) }

func (s *Service) Update(ctx context.Context, id int64, input Input) (Facility, error) {
	input, err := cleanInput(input)
	if err != nil {
		return Facility{}, err
	}
	item, err := s.store.GetFacility(ctx, id)
	if err != nil {
		return Facility{}, err
	}
	item.Name, item.Code, item.Capacity, item.Laboratory = input.Name, input.Code, input.Capacity, input.Laboratory
	return s.store.UpdateFacility(ctx, item)
}

func (s *Service) Deactivate(ctx context.Context, id int64) (Facility, error) {
	item, err := s.store.GetFacility(ctx, id)
	if err != nil {
		return Facility{}, err
	}
	item.Active = false
	return s.store.UpdateFacility(ctx, item)
}

// Reserve books a facility. With needsApproval the booking is pending until
// Approve; otherwise it is approved at once.
func (s *Service) Reserve(ctx context.Context, facilityID int64, user string, start, end time.Time, purpose string, needsApproval bool) (Reservation, error) {
	facility, err := s.store.GetFacility(ctx, facilityID)
	if err != nil {
		return Reservation{}, err
	}
	if !facility.Active || user == "" || normalized(purpose) == "" || !end.After(start) {
		return Reservation{}, ErrInvalid
	}
	if start.Before(time.Now().Add(-pastGrace)) {
		return Reservation{}, ErrPast
	}
	status := StatusApproved
	if needsApproval {
		status = StatusPending
	}
	return s.store.CreateReservation(ctx, Reservation{FacilityID: facilityID, ReservedBy: user, StartsAt: start, EndsAt: end, Purpose: normalized(purpose), Status: status})
}

// Approve confirms a pending booking.
func (s *Service) Approve(ctx context.Context, id int64, approver string) (Reservation, error) {
	return s.store.ApproveReservation(ctx, id, approver)
}

// Reject deletes a pending booking, freeing its time, and returns it so the
// requester can be told.
func (s *Service) Reject(ctx context.Context, id int64) (Reservation, error) {
	item, err := s.store.GetReservation(ctx, id)
	if err != nil {
		return Reservation{}, err
	}
	if item.Status != StatusPending {
		return Reservation{}, ErrDecided
	}
	return item, s.store.DeleteReservation(ctx, id)
}

// Pending lists booking requests that have not ended, soonest first.
func (s *Service) Pending(ctx context.Context) ([]Reservation, error) {
	return s.store.ListPending(ctx)
}

// Mine lists a user's bookings that have not ended, soonest first.
func (s *Service) Mine(ctx context.Context, user string) ([]Reservation, error) {
	return s.store.ListUserReservations(ctx, user)
}

func (s *Service) CancelReservation(ctx context.Context, id int64) error {
	return s.store.DeleteReservation(ctx, id)
}

// CancelReservationBy cancels a reservation if user made it or isManager is set.
func (s *Service) CancelReservationBy(ctx context.Context, id int64, user string, isManager bool) (Reservation, error) {
	item, err := s.store.GetReservation(ctx, id)
	if err != nil {
		return Reservation{}, err
	}
	if !isManager && item.ReservedBy != user {
		return Reservation{}, ErrForbidden
	}
	return item, s.store.DeleteReservation(ctx, id)
}

// Edit replaces a facility's details and whether it can be booked.
func (s *Service) Edit(ctx context.Context, id int64, input Input, active bool) (Facility, error) {
	input, err := cleanInput(input)
	if err != nil {
		return Facility{}, err
	}
	return s.store.UpdateFacility(ctx, Facility{ID: id, Name: input.Name, Code: input.Code, Capacity: input.Capacity, Laboratory: input.Laboratory, Active: active})
}

func (s *Service) Reservations(ctx context.Context, facilityID int64, from, to time.Time) ([]Reservation, error) {
	return s.store.ListReservations(ctx, facilityID, from, to)
}

// Available reports whether the facility is active and free for the period.
func (s *Service) Available(ctx context.Context, facilityID int64, start, end time.Time) (bool, error) {
	item, err := s.store.GetFacility(ctx, facilityID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil || !item.Active || !end.After(start) {
		return false, err
	}
	booked, err := s.store.ListReservations(ctx, facilityID, start, end)
	return err == nil && len(booked) == 0, err
}

// Suitable reports whether the facility is active, big enough and a lab if needed.
func (s *Service) Suitable(ctx context.Context, facilityID int64, students int, laboratory bool) (bool, error) {
	item, err := s.store.GetFacility(ctx, facilityID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return item.Active && item.Capacity >= students && (!laboratory || item.Laboratory), nil
}
