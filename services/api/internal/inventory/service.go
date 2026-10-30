package inventory

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("inventory item not found")
var ErrInvalid = errors.New("inventory item is invalid")
var ErrUnavailable = errors.New("inventory item is unavailable")

type State string

const (
	StateAvailable   State = "available"
	StateBorrowed    State = "borrowed"
	StateMaintenance State = "maintenance"
	StateRetired     State = "retired"
)

type Item struct {
	ID        int64     `json:"id"`
	AssetTag  string    `json:"asset_tag"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	State     State     `json:"state"`
	Holder    string    `json:"holder,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Loan struct {
	ID           int64      `json:"id"`
	ItemID       int64      `json:"item_id"`
	Borrower     string     `json:"borrower"`
	CheckedOutAt time.Time  `json:"checked_out_at"`
	ReturnedAt   *time.Time `json:"returned_at,omitempty"`
	Note         string     `json:"note,omitempty"`
}
type Service struct {
	mu    sync.RWMutex
	next  int64
	items map[int64]Item
	loans map[int64]Loan
}

func NewService() *Service { return &Service{items: map[int64]Item{}, loans: map[int64]Loan{}} }
func (s *Service) Register(_ context.Context, tag, name, category string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, name, category = strings.ToUpper(strings.TrimSpace(tag)), strings.TrimSpace(name), strings.TrimSpace(category)
	if tag == "" || name == "" || category == "" {
		return Item{}, ErrInvalid
	}
	for _, item := range s.items {
		if item.AssetTag == tag {
			return Item{}, ErrInvalid
		}
	}
	s.next++
	item := Item{ID: s.next, AssetTag: tag, Name: name, Category: category, State: StateAvailable, UpdatedAt: time.Now().UTC()}
	s.items[item.ID] = item
	return item, nil
}
func (s *Service) Get(_ context.Context, id int64) (Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[id]
	if !ok {
		return Item{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) List(_ context.Context, state State) []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Item{}
	for _, item := range s.items {
		if state == "" || item.State == state {
			result = append(result, item)
		}
	}
	return result
}
func (s *Service) Checkout(_ context.Context, itemID int64, borrower, note string) (Loan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[itemID]
	if !ok {
		return Loan{}, ErrNotFound
	}
	if item.State != StateAvailable || strings.TrimSpace(borrower) == "" {
		return Loan{}, ErrUnavailable
	}
	s.next++
	now := time.Now().UTC()
	loan := Loan{ID: s.next, ItemID: itemID, Borrower: strings.TrimSpace(borrower), CheckedOutAt: now, Note: strings.TrimSpace(note)}
	item.State, item.Holder, item.UpdatedAt = StateBorrowed, loan.Borrower, now
	s.items[itemID], s.loans[loan.ID] = item, loan
	return loan, nil
}
func (s *Service) Return(_ context.Context, loanID int64) (Loan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loan, ok := s.loans[loanID]
	if !ok {
		return Loan{}, ErrNotFound
	}
	if loan.ReturnedAt != nil {
		return Loan{}, ErrInvalid
	}
	item, ok := s.items[loan.ItemID]
	if !ok {
		return Loan{}, ErrNotFound
	}
	now := time.Now().UTC()
	loan.ReturnedAt = &now
	item.State, item.Holder, item.UpdatedAt = StateAvailable, "", now
	s.loans[loanID], s.items[item.ID] = loan, item
	return loan, nil
}
func (s *Service) SetMaintenance(_ context.Context, itemID int64, maintenance bool) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[itemID]
	if !ok {
		return Item{}, ErrNotFound
	}
	if item.State == StateBorrowed {
		return Item{}, ErrUnavailable
	}
	if maintenance {
		item.State = StateMaintenance
	} else {
		item.State = StateAvailable
	}
	item.UpdatedAt = time.Now().UTC()
	s.items[itemID] = item
	return item, nil
}
func (s *Service) Retire(_ context.Context, itemID int64) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[itemID]
	if !ok {
		return Item{}, ErrNotFound
	}
	if item.State == StateBorrowed {
		return Item{}, ErrUnavailable
	}
	item.State = StateRetired
	item.UpdatedAt = time.Now().UTC()
	s.items[itemID] = item
	return item, nil
}
