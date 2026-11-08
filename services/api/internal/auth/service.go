package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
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
	// Version must match the token's: it changes with the password.
	Version int
}

// Verifier checks an email and password. It returns ErrInvalidCredentials for
// a wrong email or password and ErrInactive for a deactivated account.
type Verifier interface {
	Verify(ctx context.Context, email, password string) (Identity, error)
	// Lookup reports who a user ID is now. It returns ErrInvalidCredentials
	// for an unknown account and ErrInactive for a deactivated one.
	Lookup(ctx context.Context, userID string) (Identity, error)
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
type tokenClaims struct {
	Role    string `json:"role"`
	Version int    `json:"ver,omitempty"`
	jwt.RegisteredClaims
}

// tokenIssuer and tokenAudience are written into every token and required
// when parsing, so tokens signed with the same key for another purpose are
// rejected.
const (
	tokenIssuer   = "campusflow-api"
	tokenAudience = "campusflow-web"
)

// Service issues and checks signed session tokens (JWT, HS256).
type Service struct {
	verifier Verifier
	secret   []byte
	now      func() time.Time
	// Sessions remembers logouts and failed logins.
	Sessions SessionStore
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
		Sessions:   NewMemorySessions(),
		now:        time.Now,
		SessionTTL: DefaultSessionTTL,
	}, nil
}

func normalize(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func (s *Service) Login(ctx context.Context, input LoginInput) (Token, error) {
	email := normalize(input.Email)
	now := s.now()

	until, err := s.Sessions.LockedUntil(ctx, email)
	if err != nil {
		return Token{}, err
	}
	if until.After(now) {
		return Token{}, ErrLocked
	}
	if !strings.Contains(email, "@") || input.Password == "" {
		return Token{}, s.fail(ctx, email, now)
	}

	identity, err := s.verifier.Verify(ctx, email, input.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		return Token{}, s.fail(ctx, email, now)
	}
	if err != nil {
		return Token{}, err
	}
	if err := s.Sessions.ClearFailures(ctx, email); err != nil {
		return Token{}, err
	}
	return s.issue(identity, now)
}

// IssueFor starts a session for an identity proven some other way than a
// password, such as single sign-on. The caller must have verified it.
func (s *Service) IssueFor(identity Identity) (Token, error) {
	if identity.UserID == "" {
		return Token{}, ErrInvalidCredentials
	}
	return s.issue(identity, s.now())
}

func (s *Service) issue(identity Identity, now time.Time) (Token, error) {
	id, err := randomID()
	if err != nil {
		return Token{}, err
	}
	expires := now.Add(s.SessionTTL)
	claims := tokenClaims{
		Role:    identity.Role,
		Version: identity.Version,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        id,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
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

// fail counts a failed login and returns the error to give for it.
func (s *Service) fail(ctx context.Context, email string, now time.Time) error {
	if err := s.Sessions.RecordFailure(ctx, email, now.Add(lockDuration)); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

func (s *Service) parse(value string) (tokenClaims, error) {
	var claims tokenClaims
	_, err := jwt.ParseWithClaims(value, &claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(s.now),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return tokenClaims{}, ErrTokenExpired
	}
	if err != nil || claims.Subject == "" || claims.ID == "" {
		return tokenClaims{}, ErrInvalidCredentials
	}
	return claims, nil
}

// ValidateToken checks the signature, expiry and logout state of a token, and
// that its account is still active. The returned role is the account's current
// one, not the one it had when the token was issued.
func (s *Service) ValidateToken(ctx context.Context, value string) (Claims, error) {
	claims, err := s.parse(value)
	if err != nil {
		return Claims{}, err
	}
	revoked, err := s.Sessions.IsRevoked(ctx, claims.ID)
	if err != nil {
		return Claims{}, err
	}
	if revoked {
		return Claims{}, ErrInvalidCredentials
	}
	identity, err := s.verifier.Lookup(ctx, claims.Subject)
	if err != nil {
		return Claims{}, err
	}
	if identity.Version != claims.Version {
		return Claims{}, ErrInvalidCredentials
	}
	return Claims{UserID: identity.UserID, Role: identity.Role}, nil
}

// Logout revokes a token until it would have expired anyway.
func (s *Service) Logout(ctx context.Context, value string) error {
	claims, err := s.parse(value)
	if err != nil {
		return err
	}
	return s.Sessions.Revoke(ctx, claims.ID, claims.ExpiresAt.Time)
}

func randomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
