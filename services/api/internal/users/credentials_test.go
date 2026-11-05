package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"campusflow/services/api/internal/auth"
)

func TestPasswordsAreStoredHashed(t *testing.T) {
	repository := NewMemoryRepository()
	service := NewService(repository)
	ctx := context.Background()
	if _, err := service.Create(ctx, RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleFaculty}, "password1"); err != nil {
		t.Fatal(err)
	}
	_, hash, err := repository.FindByEmail(ctx, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "password1" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("password was not stored as a bcrypt hash: %q", hash)
	}
}

func TestVerify(t *testing.T) {
	service := NewService(NewMemoryRepository())
	ctx := context.Background()
	created, err := service.Create(ctx, RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleFaculty}, "password1")
	if err != nil {
		t.Fatal(err)
	}

	identity, err := service.Verify(ctx, " A@Example.com ", "password1")
	if err != nil || identity.UserID != created.ID || identity.Role != string(RoleFaculty) {
		t.Fatalf("unexpected identity: %+v %v", identity, err)
	}
	if _, err := service.Verify(ctx, "a@example.com", "wrong-password"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: got %v", err)
	}
	if _, err := service.Verify(ctx, "nobody@example.com", "password1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("unknown email: got %v", err)
	}
	if _, err := service.Deactivate(ctx, RoleSuperAdmin, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Verify(ctx, "a@example.com", "password1"); !errors.Is(err, auth.ErrInactive) {
		t.Fatalf("deactivated user: got %v", err)
	}
}

func TestEnsureSuperAdmin(t *testing.T) {
	service := NewService(NewMemoryRepository())
	ctx := context.Background()
	created, err := service.EnsureSuperAdmin(ctx, "root@example.com", "Root", "password1")
	if err != nil || !created {
		t.Fatalf("first call should create the admin: %v %v", created, err)
	}
	created, err = service.EnsureSuperAdmin(ctx, "ROOT@example.com", "Root", "other-password")
	if err != nil || created {
		t.Fatalf("second call should do nothing: %v %v", created, err)
	}
	identity, err := service.Verify(ctx, "root@example.com", "password1")
	if err != nil || identity.Role != string(RoleSuperAdmin) {
		t.Fatalf("admin should log in with the original password: %+v %v", identity, err)
	}
	if _, err := service.EnsureSuperAdmin(ctx, "new@example.com", "New", "short"); err == nil {
		t.Fatal("short password should be rejected")
	}
}
