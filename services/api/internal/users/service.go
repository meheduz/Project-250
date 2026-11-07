package users

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"campusflow/services/api/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

var ErrNotFound = errors.New("user not found")
var ErrConflict = errors.New("user already exists")
var ErrForbidden = errors.New("user operation forbidden")

type Repository interface {
	Create(context.Context, User, string) (User, error)
	Get(context.Context, string) (User, error)
	List(context.Context, Filter) ([]User, error)
	Update(context.Context, string, User, string) (User, error)
	// SetPassword stores a new hash and bumps the token version.
	SetPassword(context.Context, string, string) error
	// FindByEmail returns the user and stored password hash.
	FindByEmail(context.Context, string) (User, string, error)
}

type MemoryRepository struct {
	mu        sync.RWMutex
	users     map[string]User
	passwords map[string]string
	sequence  int64
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{users: make(map[string]User), passwords: make(map[string]string)}
}

func (r *MemoryRepository) Create(_ context.Context, user User, passwordHash string) (User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if existing.Email == user.Email {
			return User{}, ErrConflict
		}
	}
	r.sequence++
	user.ID = stringID(r.sequence)
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	user.Active = true
	r.users[user.ID] = user
	r.passwords[user.ID] = passwordHash
	return user.PublicCopy(), nil
}

func stringID(sequence int64) string { return "user-" + formatInt(sequence) }
func formatInt(value int64) string {
	if value == 0 {
		return "0"
	}
	result := ""
	for value > 0 {
		result = string(rune('0'+value%10)) + result
		value /= 10
	}
	return result
}

func (r *MemoryRepository) Get(_ context.Context, id string) (User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	user, ok := r.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return user.PublicCopy(), nil
}

func (r *MemoryRepository) List(_ context.Context, filter Filter) ([]User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	filter = filter.Normalize()
	result := make([]User, 0)
	for _, user := range r.users {
		if filter.Matches(user) {
			result = append(result, user.PublicCopy())
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	start := filter.Offset
	if start > len(result) {
		start = len(result)
	}
	end := start + filter.Limit
	if end > len(result) {
		end = len(result)
	}
	return result[start:end], nil
}

func (r *MemoryRepository) Update(_ context.Context, id string, user User, _ string) (User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	user.ID = id
	user.CreatedAt = existing.CreatedAt
	user.UpdatedAt = time.Now().UTC()
	user.TokenVersion = existing.TokenVersion
	r.users[id] = user
	return user.PublicCopy(), nil
}

func (r *MemoryRepository) FindByEmail(_ context.Context, email string) (User, string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for id, user := range r.users {
		if user.Email == email {
			return user.PublicCopy(), r.passwords[id], nil
		}
	}
	return User{}, "", ErrNotFound
}

func (r *MemoryRepository) SetPassword(_ context.Context, id, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	user, ok := r.users[id]
	if !ok {
		return ErrNotFound
	}
	user.TokenVersion++
	user.UpdatedAt = time.Now().UTC()
	r.users[id], r.passwords[id] = user, hash
	return nil
}

type Service struct{ repository Repository }

const minPasswordLength = 8

// dummyHash is compared against when an email is unknown, so a login takes
// the same time whether or not the account exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("campusflow-timing-guard"), bcrypt.DefaultCost)

func hashPassword(password string) (string, error) {
	if len(password) < minPasswordLength {
		return "", ErrPasswordTooShort
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", ErrPasswordTooLong
	}
	return string(hash), err
}

// Verify implements auth.Verifier using the stored bcrypt hashes.
func (s *Service) Verify(ctx context.Context, email, password string) (auth.Identity, error) {
	user, hash, err := s.repository.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	if err != nil {
		return auth.Identity{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	if !user.Active {
		return auth.Identity{}, auth.ErrInactive
	}
	return auth.Identity{UserID: user.ID, Role: string(user.Role), Version: user.TokenVersion}, nil
}

// IdentityByEmail finds the account for an email that an identity provider
// has already verified (single sign-on). No password is checked.
func (s *Service) IdentityByEmail(ctx context.Context, email string) (auth.Identity, error) {
	user, _, err := s.repository.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, ErrNotFound) {
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	if err != nil {
		return auth.Identity{}, err
	}
	if !user.Active {
		return auth.Identity{}, auth.ErrInactive
	}
	return auth.Identity{UserID: user.ID, Role: string(user.Role), Version: user.TokenVersion}, nil
}

// Lookup implements auth.Verifier: it reports the role an account holds now,
// so deactivation and role changes apply to tokens that were already issued.
func (s *Service) Lookup(ctx context.Context, userID string) (auth.Identity, error) {
	user, err := s.repository.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	if err != nil {
		return auth.Identity{}, err
	}
	if !user.Active {
		return auth.Identity{}, auth.ErrInactive
	}
	return auth.Identity{UserID: user.ID, Role: string(user.Role), Version: user.TokenVersion}, nil
}

// EnsureSuperAdmin creates the first super admin if no user has this email.
// It is meant for startup, before anyone can log in.
func (s *Service) EnsureSuperAdmin(ctx context.Context, email, fullName, password string) (bool, error) {
	input := CreateInput{Email: email, FullName: fullName, Role: RoleSuperAdmin}.Normalize()
	if err := input.Validate(); err != nil {
		return false, err
	}
	if _, _, err := s.repository.FindByEmail(ctx, input.Email); err == nil {
		return false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return false, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return false, err
	}
	_, err = s.repository.Create(ctx, User{Email: input.Email, FullName: input.FullName, Role: input.Role}, hash)
	return err == nil, err
}

func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Create(ctx context.Context, actor Role, input CreateInput, password string) (User, error) {
	if !CanCreate(actor) {
		return User{}, ErrForbidden
	}
	if err := input.Validate(); err != nil {
		return User{}, err
	}
	if !CanAssign(actor, input.Role) {
		return User{}, ErrForbidden
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	input = input.Normalize()
	return s.repository.Create(ctx, User{Email: input.Email, FullName: input.FullName, Role: input.Role, DepartmentID: input.DepartmentID}, hash)
}

func (s *Service) Get(ctx context.Context, id string) (User, error) { return s.repository.Get(ctx, id) }
func (s *Service) List(ctx context.Context, filter Filter) ([]User, error) {
	return s.repository.List(ctx, filter)
}

func (s *Service) Update(ctx context.Context, actor Role, id string, input UpdateInput) (User, error) {
	if !CanUpdate(actor) {
		return User{}, ErrForbidden
	}
	if err := input.Validate(); err != nil {
		return User{}, err
	}
	existing, err := s.repository.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if !existing.CanBeManagedBy(actor) || !CanAssign(actor, input.Role) {
		return User{}, ErrForbidden
	}
	// Turning an account on or off needs the same right as deactivating it.
	if input.Active != nil && *input.Active != existing.Active && !CanDeactivate(actor) {
		return User{}, ErrForbidden
	}
	input = input.Normalize()
	existing.FullName = input.FullName
	existing.Role = input.Role
	existing.DepartmentID = input.DepartmentID
	if input.Active != nil {
		existing.Active = *input.Active
	}
	return s.repository.Update(ctx, id, existing, "")
}

func (s *Service) Deactivate(ctx context.Context, actor Role, id string) (User, error) {
	if !CanDeactivate(actor) {
		return User{}, ErrForbidden
	}
	existing, err := s.repository.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if !existing.CanBeManagedBy(actor) {
		return User{}, ErrForbidden
	}
	existing.Active = false
	return s.repository.Update(ctx, id, existing, "")
}

// ChangePassword lets a signed-in user replace their own password.
func (s *Service) ChangePassword(ctx context.Context, id, current, next string) error {
	user, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	_, hash, err := s.repository.FindByEmail(ctx, user.Email)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return ErrWrongPassword
	}
	return s.setPassword(ctx, id, next)
}

// ResetPassword lets an admin set the password of an account they manage.
func (s *Service) ResetPassword(ctx context.Context, actor Role, id, next string) error {
	user, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if !CanDeactivate(actor) || !user.CanBeManagedBy(actor) {
		return ErrForbidden
	}
	return s.setPassword(ctx, id, next)
}

func (s *Service) setPassword(ctx context.Context, id, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.repository.SetPassword(ctx, id, hash)
}
