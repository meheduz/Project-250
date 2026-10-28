package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrLocked = errors.New("account temporarily locked")
var ErrInactive = errors.New("account is inactive")
var ErrTokenExpired = errors.New("token has expired")

type Account struct {
	ID       string
	Email    string
	Password string
	Role     string
	Active   bool
}
type Token struct {
	Value     string
	UserID    string
	Role      string
	ExpiresAt time.Time
}
type LoginInput struct {
	Email    string
	Password string
}
type Failure struct {
	Count int
	Until time.Time
}
type Service struct {
	mu       sync.Mutex
	accounts map[string]Account
	failures map[string]Failure
	tokens   map[string]Token
	now      func() time.Time
	sequence int
}

func NewService() *Service {
	return &Service{accounts: map[string]Account{}, failures: map[string]Failure{}, tokens: map[string]Token{}, now: time.Now}
}
func (s *Service) AddAccount(account Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	account.Email = normalize(account.Email)
	s.accounts[account.Email] = account
}
func normalize(value string) string { return strings.ToLower(strings.TrimSpace(value)) }
func validLogin(input LoginInput) bool {
	return strings.Contains(normalize(input.Email), "@") && len(input.Password) >= 8
}
func (s *Service) Login(_ context.Context, input LoginInput) (Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	email := normalize(input.Email)
	failure := s.failures[email]
	now := s.now()
	if failure.Until.After(now) {
		return Token{}, ErrLocked
	}
	account, ok := s.accounts[email]
	if !ok || !validLogin(input) || account.Password != input.Password {
		s.recordFailure(email, now)
		return Token{}, ErrInvalidCredentials
	}
	if !account.Active {
		return Token{}, ErrInactive
	}
	delete(s.failures, email)
	s.sequence++
	token := Token{Value: "session-" + account.ID + "-" + string(rune('0'+s.sequence)), UserID: account.ID, Role: account.Role, ExpiresAt: now.Add(24 * time.Hour)}
	s.tokens[token.Value] = token
	return token, nil
}
func (s *Service) recordFailure(email string, now time.Time) {
	failure := s.failures[email]
	failure.Count++
	if failure.Count >= 5 {
		failure.Until = now.Add(15 * time.Minute)
		failure.Count = 0
	}
	s.failures[email] = failure
}
func (s *Service) ValidateToken(value string) (Claims, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.tokens[value]
	if !ok {
		return Claims{}, ErrInvalidCredentials
	}
	if !token.ExpiresAt.After(s.now()) {
		delete(s.tokens, value)
		return Claims{}, ErrTokenExpired
	}
	return Claims{UserID: token.UserID, Role: token.Role}, nil
}
func (s *Service) Logout(value string) { s.mu.Lock(); defer s.mu.Unlock(); delete(s.tokens, value) }
func (s *Service) ActiveSessions() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.tokens) }
