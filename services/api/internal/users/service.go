package users

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("user not found")
var ErrConflict = errors.New("user already exists")
var ErrForbidden = errors.New("user operation forbidden")

type Repository interface {
	Create(context.Context, User, string) (User, error)
	Get(context.Context, string) (User, error)
	List(context.Context, Filter) ([]User, error)
	Update(context.Context, string, User, string) (User, error)
}

type MemoryRepository struct { mu sync.RWMutex; users map[string]User; passwords map[string]string; sequence int64 }

func NewMemoryRepository() *MemoryRepository { return &MemoryRepository{users: make(map[string]User), passwords: make(map[string]string)} }

func (r *MemoryRepository) Create(_ context.Context, user User, password string) (User, error) {
	r.mu.Lock(); defer r.mu.Unlock()
	for _, existing := range r.users { if existing.Email == user.Email { return User{}, ErrConflict } }
	r.sequence++; user.ID = stringID(r.sequence); now := time.Now().UTC(); user.CreatedAt = now; user.UpdatedAt = now; user.Active = true
	r.users[user.ID] = user; r.passwords[user.ID] = password
	return user.PublicCopy(), nil
}

func stringID(sequence int64) string { return "user-" + formatInt(sequence) }
func formatInt(value int64) string { if value == 0 { return "0" }; result := ""; for value > 0 { result = string(rune('0'+value%10)) + result; value /= 10 }; return result }

func (r *MemoryRepository) Get(_ context.Context, id string) (User, error) { r.mu.RLock(); defer r.mu.RUnlock(); user, ok := r.users[id]; if !ok { return User{}, ErrNotFound }; return user.PublicCopy(), nil }

func (r *MemoryRepository) List(_ context.Context, filter Filter) ([]User, error) {
	r.mu.RLock(); defer r.mu.RUnlock(); filter = filter.Normalize(); result := make([]User, 0)
	for _, user := range r.users { if filter.Matches(user) { result = append(result, user.PublicCopy()) } }
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	start := filter.Offset; if start > len(result) { start = len(result) }; end := start + filter.Limit; if end > len(result) { end = len(result) }
	return result[start:end], nil
}

func (r *MemoryRepository) Update(_ context.Context, id string, user User, _ string) (User, error) {
	r.mu.Lock(); defer r.mu.Unlock(); existing, ok := r.users[id]; if !ok { return User{}, ErrNotFound }; user.ID = id; user.CreatedAt = existing.CreatedAt; user.UpdatedAt = time.Now().UTC(); r.users[id] = user; return user.PublicCopy(), nil
}

type Service struct { repository Repository }
func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Create(ctx context.Context, actor Role, input CreateInput, password string) (User, error) {
	if !CanCreate(actor) { return User{}, ErrForbidden }; if err := input.Validate(); err != nil { return User{}, err }; if len(password) < 8 { return User{}, errors.New("password must contain at least eight characters") }
	input = input.Normalize(); return s.repository.Create(ctx, User{Email: input.Email, FullName: input.FullName, Role: input.Role, DepartmentID: input.DepartmentID}, password)
}

func (s *Service) Get(ctx context.Context, id string) (User, error) { return s.repository.Get(ctx, id) }
func (s *Service) List(ctx context.Context, filter Filter) ([]User, error) { return s.repository.List(ctx, filter) }

func (s *Service) Update(ctx context.Context, actor Role, id string, input UpdateInput) (User, error) {
	if !CanUpdate(actor) { return User{}, ErrForbidden }; if err := input.Validate(); err != nil { return User{}, err }; existing, err := s.repository.Get(ctx, id); if err != nil { return User{}, err }; if !existing.CanBeManagedBy(actor) { return User{}, ErrForbidden }
	input = input.Normalize(); existing.FullName = input.FullName; existing.Role = input.Role; existing.DepartmentID = input.DepartmentID; if input.Active != nil { existing.Active = *input.Active }; return s.repository.Update(ctx, id, existing, "")
}

func (s *Service) Deactivate(ctx context.Context, actor Role, id string) (User, error) {
	if !CanDeactivate(actor) { return User{}, ErrForbidden }; existing, err := s.repository.Get(ctx, id); if err != nil { return User{}, err }; if !existing.CanBeManagedBy(actor) { return User{}, ErrForbidden }; existing.Active = false; return s.repository.Update(ctx, id, existing, "")
}
