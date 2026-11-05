package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrLocked = errors.New("account temporarily locked")
var ErrInactive = errors.New("account is inactive")
var ErrTokenExpired = errors.New("token has expired")
var ErrWeakSecret = errors.New("token signing secret must be at least 32 bytes")

// DefaultSessionTTL is used when no session length is configured.
const DefaultSessionTTL = 24 * time.Hour

const (
	maxFailures  = 5
	lockDuration = 15 * time.Minute
)

// Identity is who a verified login belongs to.
type Identity struct {
	UserID string
	Role   string
}

// Verifier checks an email and password. It returns ErrInvalidCredentials for
// a wrong email or password and ErrInactive for a deactivated account.
type Verifier interface {
	Verify(ctx context.Context, email, password string) (Identity, error)
}

type Token struct {
	Value     string    `json:"token"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type Failure struct {
	Count int
	Until time.Time
}

type tokenClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Service issues and checks signed session tokens (JWT, HS256).
type Service struct {
	mu       sync.Mutex
	verifier Verifier
	secret   []byte
	failures map[string]Failure
	revoked  map[string]time.Time
	now      func() time.Time
	// SessionTTL is how long a login token stays valid.
	SessionTTL time.Duration
}

func NewService(verifier Verifier, secret []byte) (*Service, error) {
	if len(secret) < 32 {
		return nil, ErrWeakSecret
	}
	return &Service{
		verifier:   verifier,
		secret:     append([]byte(nil), secret...),
		failures:   map[string]Failure{},
		revoked:    map[string]time.Time{},
		now:        time.Now,
		SessionTTL: DefaultSessionTTL,
	}, nil
}

func normalize(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func (s *Service) Login(ctx context.Context, input LoginInput) (Token, error) {
	email := normalize(input.Email)
	now := s.now()

	s.mu.Lock()
	locked := s.failures[email].Until.After(now)
	s.mu.Unlock()
	if locked {
		return Token{}, ErrLocked
	}
	if !strings.Contains(email, "@") || input.Password == "" {
		s.recordFailure(email, now)
		return Token{}, ErrInvalidCredentials
	}

	identity, err := s.verifier.Verify(ctx, email, input.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		s.recordFailure(email, now)
		return Token{}, ErrInvalidCredentials
	}
	if err != nil {
		return Token{}, err
	}

	s.mu.Lock()
	delete(s.failures, email)
	s.mu.Unlock()
	return s.issue(identity, now)
}

func (s *Service) issue(identity Identity, now time.Time) (Token, error) {
	id, err := randomID()
	if err != nil {
		return Token{}, err
	}
	expires := now.Add(s.SessionTTL)
	claims := tokenClaims{
		Role: identity.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        id,
			Subject:   identity.UserID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return Token{}, err
	}
	return Token{Value: value, UserID: identity.UserID, Role: identity.Role, ExpiresAt: expires}, nil
}

func (s *Service) recordFailure(email string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	failure := s.failures[email]
	failure.Count++
	if failure.Count >= maxFailures {
		failure.Until = now.Add(lockDuration)
		failure.Count = 0
	}
	s.failures[email] = failure
}

func (s *Service) parse(value string) (tokenClaims, error) {
	var claims tokenClaims
	_, err := jwt.ParseWithClaims(value, &claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(s.now),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return tokenClaims{}, ErrTokenExpired
	}
	if err != nil || claims.Subject == "" || claims.ID == "" {
		return tokenClaims{}, ErrInvalidCredentials
	}
	return claims, nil
}

// ValidateToken checks the signature, expiry and logout state of a token.
func (s *Service) ValidateToken(value string) (Claims, error) {
	claims, err := s.parse(value)
	if err != nil {
		return Claims{}, err
	}
	s.mu.Lock()
	_, revoked := s.revoked[claims.ID]
	s.mu.Unlock()
	if revoked {
		return Claims{}, ErrInvalidCredentials
	}
	return Claims{UserID: claims.Subject, Role: claims.Role}, nil
}

// Logout revokes a token until it would have expired anyway.
func (s *Service) Logout(value string) error {
	claims, err := s.parse(value)
	if err != nil {
		return err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, expires := range s.revoked {
		if !expires.After(now) {
			delete(s.revoked, id)
		}
	}
	s.revoked[claims.ID] = claims.ExpiresAt.Time
	return nil
}

func randomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
