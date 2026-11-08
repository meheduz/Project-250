package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("test-secret-that-is-at-least-32-bytes-long")

type fakeVerifier struct {
	email, password string
	inactive        bool
}

func (f fakeVerifier) Verify(_ context.Context, email, password string) (Identity, error) {
	if email != f.email || password != f.password {
		return Identity{}, ErrInvalidCredentials
	}
	if f.inactive {
		return Identity{}, ErrInactive
	}
	return Identity{UserID: "u-1", Role: "super_admin"}, nil
}

func (f fakeVerifier) Lookup(_ context.Context, userID string) (Identity, error) {
	if f.inactive {
		return Identity{}, ErrInactive
	}
	return Identity{UserID: userID, Role: "super_admin"}, nil
}

func newTestService(t *testing.T, verifier Verifier) *Service {
	t.Helper()
	service, err := NewService(verifier, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func admin() fakeVerifier { return fakeVerifier{email: "admin@example.com", password: "password1"} }

func login(t *testing.T, service *Service) Token {
	t.Helper()
	token, err := service.Login(context.Background(), LoginInput{Email: "admin@example.com", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestWeakSecretIsRejected(t *testing.T) {
	if _, err := NewService(admin(), []byte("short")); !errors.Is(err, ErrWeakSecret) {
		t.Fatalf("expected weak secret error, got %v", err)
	}
}

func TestLoginAndTokenValidation(t *testing.T) {
	service := newTestService(t, admin())
	token, err := service.Login(context.Background(), LoginInput{Email: " ADMIN@EXAMPLE.COM ", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(token.Value, ".") != 2 {
		t.Fatalf("expected a JWT, got %q", token.Value)
	}
	claims, err := service.ValidateToken(context.Background(), token.Value)
	if err != nil || claims.UserID != "u-1" || claims.Role != "super_admin" {
		t.Fatalf("unexpected claims: %+v %v", claims, err)
	}
}

func TestTamperedAndForeignTokensAreRejected(t *testing.T) {
	service := newTestService(t, admin())
	token := login(t, service)
	if _, err := service.ValidateToken(context.Background(), token.Value+"x"); err == nil {
		t.Fatal("tampered token accepted")
	}
	other := newTestService(t, admin())
	other.secret = []byte("a-different-secret-that-is-32-bytes-or-more")
	if _, err := other.ValidateToken(context.Background(), token.Value); err == nil {
		t.Fatal("token signed with another secret accepted")
	}
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"sub": "u-1", "role": "super_admin", "jti": "x", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := service.ValidateToken(context.Background(), unsigned); err == nil {
		t.Fatal("unsigned token accepted")
	}
	// Correctly signed, but missing the issuer and audience this API sets.
	foreign, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "u-1", "role": "super_admin", "jti": "x", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}).SignedString(service.secret)
	if _, err := service.ValidateToken(context.Background(), foreign); err == nil {
		t.Fatal("token without issuer and audience accepted")
	}
}

func TestInvalidCredentials(t *testing.T) {
	service := newTestService(t, admin())
	if _, err := service.Login(context.Background(), LoginInput{Email: "admin@example.com", Password: "wrongpass"}); err != ErrInvalidCredentials {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}

func TestInactiveAccount(t *testing.T) {
	verifier := admin()
	verifier.inactive = true
	service := newTestService(t, verifier)
	if _, err := service.Login(context.Background(), LoginInput{Email: "admin@example.com", Password: "password1"}); err != ErrInactive {
		t.Fatalf("expected inactive, got %v", err)
	}
}

func TestLogout(t *testing.T) {
	service := newTestService(t, admin())
	token := login(t, service)
	if err := service.Logout(context.Background(), token.Value); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ValidateToken(context.Background(), token.Value); err == nil {
		t.Fatal("logged out token remained valid")
	}
	if _, err := service.ValidateToken(context.Background(), login(t, service).Value); err != nil {
		t.Fatalf("a new login should still work: %v", err)
	}
}

func TestTokenExpiry(t *testing.T) {
	service := newTestService(t, admin())
	current := time.Now()
	service.now = func() time.Time { return current }
	token := login(t, service)
	current = current.Add(25 * time.Hour)
	if _, err := service.ValidateToken(context.Background(), token.Value); err != ErrTokenExpired {
		t.Fatalf("expected expiry, got %v", err)
	}
}

func TestLoginLockout(t *testing.T) {
	service := newTestService(t, admin())
	current := time.Now()
	service.now = func() time.Time { return current }
	input := LoginInput{Email: "admin@example.com", Password: "badpass1"}
	for i := 0; i < maxFailures; i++ {
		_, _ = service.Login(context.Background(), input)
	}
	if _, err := service.Login(context.Background(), LoginInput{Email: "admin@example.com", Password: "password1"}); err != ErrLocked {
		t.Fatalf("expected lockout even with the right password, got %v", err)
	}
	current = current.Add(lockDuration + time.Minute)
	login(t, service)
}
