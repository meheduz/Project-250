package facilities

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Store keeps facilities and reservations. Implementations return
// ErrNotFound, ErrDuplicate (facility code taken) and ErrConflict
// (overlapping reservation for the same facility).
type Store interface {
	CreateFacility(ctx context.Context, item Facility) (Facility, error)
	GetFacility(ctx context.Context, id int64) (Facility, error)
	ListFacilities(ctx context.Context) ([]Facility, error)
	UpdateFacility(ctx context.Context, item Facility) (Facility, error)
	// CreateReservation must reject overlaps atomically.
	CreateReservation(ctx context.Context, item Reservation) (Reservation, error)
	GetReservation(ctx context.Context, id int64) (Reservation, error)
	DeleteReservation(ctx context.Context, id int64) error
	ListReservations(ctx context.Context, facilityID int64, from, to time.Time) ([]Reservation, error)
}

// MemoryStore keeps data in memory; it is lost on restart.
type MemoryStore struct {
	mu           sync.RWMutex
	next         int64
	facilities   map[int64]Facility
	reservations map[int64]Reservation
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{facilities: map[int64]Facility{}, reservations: map[int64]Reservation{}}
}

func overlaps(startA, endA, startB, endB time.Time) bool {
	return startA.Before(endB) && startB.Before(endA)
}

func (m *MemoryStore) CreateFacility(_ context.Context, item Facility) (Facility, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.facilities {
		if existing.Code == item.Code {
			return Facility{}, ErrDuplicate
		}
	}
	m.next++
	item.ID = m.next
	m.facilities[item.ID] = item
	return item, nil
}

func (m *MemoryStore) GetFacility(_ context.Context, id int64) (Facility, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.facilities[id]
	if !ok {
		return Facility{}, ErrNotFound
	}
	return item, nil
}

func (m *MemoryStore) ListFacilities(_ context.Context) ([]Facility, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]Facility, 0, len(m.facilities))
	for _, item := range m.facilities {
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (m *MemoryStore) UpdateFacility(_ context.Context, item Facility) (Facility, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.facilities[item.ID]; !ok {
		return Facility{}, ErrNotFound
	}
	for id, other := range m.facilities {
		if id != item.ID && other.Code == item.Code {
			return Facility{}, ErrDuplicate
		}
	}
	m.facilities[item.ID] = item
	return item, nil
}

func (m *MemoryStore) CreateReservation(_ context.Context, item Reservation) (Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.facilities[item.FacilityID]; !ok {
		return Reservation{}, ErrNotFound
	}
	for _, existing := range m.reservations {
		if existing.FacilityID == item.FacilityID && overlaps(item.StartsAt, item.EndsAt, existing.StartsAt, existing.EndsAt) {
			return Reservation{}, ErrConflict
		}
	}
	m.next++
	item.ID = m.next
	m.reservations[item.ID] = item
	return item, nil
}

func (m *MemoryStore) GetReservation(_ context.Context, id int64) (Reservation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.reservations[id]
	if !ok {
		return Reservation{}, ErrNotFound
	}
	return item, nil
}

func (m *MemoryStore) DeleteReservation(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.reservations[id]; !ok {
		return ErrNotFound
	}
	delete(m.reservations, id)
	return nil
}

func (m *MemoryStore) ListReservations(_ context.Context, facilityID int64, from, to time.Time) ([]Reservation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := []Reservation{}
	for _, item := range m.reservations {
		if item.FacilityID == facilityID && overlaps(item.StartsAt, item.EndsAt, from, to) {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].StartsAt.Before(result[j].StartsAt) })
	return result, nil
}
