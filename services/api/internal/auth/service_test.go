package auth

import (
	"context"
	"testing"
	"time"
)

func account() Account {
	return Account{ID: "u-1", Email: "admin@example.com", Password: "password1", Role: "super_admin", Active: true}
}
func TestLoginAndTokenValidation(t *testing.T) {
	service := NewService()
	service.AddAccount(account())
	token, err := service.Login(context.Background(), LoginInput{Email: " ADMIN@EXAMPLE.COM ", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := service.ValidateToken(token.Value)
	if err != nil || claims.UserID != "u-1" || claims.Role != "super_admin" {
		t.Fatalf("unexpected claims: %+v %v", claims, err)
	}
}
func TestInvalidCredentials(t *testing.T) {
	service := NewService()
	service.AddAccount(account())
	if _, err := service.Login(context.Background(), LoginInput{Email: "admin@example.com", Password: "wrongpass"}); err != ErrInvalidCredentials {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}
func TestInactiveAccount(t *testing.T) {
	service := NewService()
	item := account()
	item.Active = false
	service.AddAccount(item)
	if _, err := service.Login(context.Background(), LoginInput{Email: item.Email, Password: item.Password}); err != ErrInactive {
		t.Fatalf("expected inactive, got %v", err)
	}
}
func TestLogout(t *testing.T) {
	service := NewService()
	service.AddAccount(account())
	token, _ := service.Login(context.Background(), LoginInput{Email: account().Email, Password: account().Password})
	service.Logout(token.Value)
	if service.ActiveSessions() != 0 {
		t.Fatal("session was not removed")
	}
	if _, err := service.ValidateToken(token.Value); err == nil {
		t.Fatal("logged out token remained valid")
	}
}
func TestTokenExpiry(t *testing.T) {
	service := NewService()
	current := time.Now()
	service.now = func() time.Time { return current }
	service.AddAccount(account())
	token, _ := service.Login(context.Background(), LoginInput{Email: account().Email, Password: account().Password})
	current = current.Add(25 * time.Hour)
	if _, err := service.ValidateToken(token.Value); err != ErrTokenExpired {
		t.Fatalf("expected expiry, got %v", err)
	}
}
func TestLoginLockout(t *testing.T) {
	service := NewService()
	current := time.Now()
	service.now = func() time.Time { return current }
	service.AddAccount(account())
	input := LoginInput{Email: account().Email, Password: "badpass1"}
	for i := 0; i < 5; i++ {
		_, _ = service.Login(context.Background(), input)
	}
	if _, err := service.Login(context.Background(), input); err != ErrLocked {
		t.Fatalf("expected lockout, got %v", err)
	}
	current = current.Add(16 * time.Minute)
	if _, err := service.Login(context.Background(), LoginInput{Email: account().Email, Password: account().Password}); err != nil {
		t.Fatal(err)
	}
}
