package users

import (
	"context"
	"testing"
)

func TestCreateAndGetUser(t *testing.T) {
	service := NewService(NewMemoryRepository())
	created, err := service.Create(context.Background(), RoleSuperAdmin, CreateInput{Email: "ADMIN@EXAMPLE.COM", FullName: "System Administrator", Role: RoleFaculty}, "password1")
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Email != "admin@example.com" || !created.Active {
		t.Fatalf("unexpected user: %+v", created)
	}
	loaded, err := service.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != created.ID {
		t.Fatal("user identity changed")
	}
}

func TestCreateRequiresPermission(t *testing.T) {
	service := NewService(NewMemoryRepository())
	if _, err := service.Create(context.Background(), RoleFaculty, CreateInput{Email: "a@example.com", FullName: "A User", Role: RoleStudent}, "password1"); err != ErrForbidden {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCreateValidatesInput(t *testing.T) {
	service := NewService(NewMemoryRepository())
	cases := []CreateInput{{FullName: "A", Role: RoleStudent}, {Email: "bad", FullName: "A", Role: RoleStudent}, {Email: "a@example.com", Role: RoleStudent}, {Email: "a@example.com", FullName: "A"}}
	for _, input := range cases {
		if _, err := service.Create(context.Background(), RoleSuperAdmin, input, "password1"); err == nil {
			t.Fatalf("expected validation error for %+v", input)
		}
	}
	if _, err := service.Create(context.Background(), RoleSuperAdmin, CreateInput{Email: "a@example.com", FullName: "A", Role: RoleStudent}, "short"); err == nil {
		t.Fatal("short password should fail")
	}
}

func TestDuplicateEmailIsRejected(t *testing.T) {
	service := NewService(NewMemoryRepository())
	input := CreateInput{Email: "same@example.com", FullName: "First", Role: RoleStudent}
	if _, err := service.Create(context.Background(), RoleSuperAdmin, input, "password1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(context.Background(), RoleSuperAdmin, input, "password1"); err != ErrConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestListFiltersUsers(t *testing.T) {
	service := NewService(NewMemoryRepository())
	ctx := context.Background()
	users := []CreateInput{{Email: "faculty@example.com", FullName: "Faculty One", Role: RoleFaculty, DepartmentID: 1}, {Email: "student@example.com", FullName: "Student One", Role: RoleStudent, DepartmentID: 1}, {Email: "other@example.com", FullName: "Other User", Role: RoleStudent, DepartmentID: 2}}
	for _, input := range users {
		if _, err := service.Create(ctx, RoleSuperAdmin, input, "password1"); err != nil {
			t.Fatal(err)
		}
	}
	result, err := service.List(ctx, Filter{Role: RoleStudent, DepartmentID: 1})
	if err != nil || len(result) != 1 || result[0].Email != "student@example.com" {
		t.Fatalf("unexpected filtered result: %+v %v", result, err)
	}
	query, err := service.List(ctx, Filter{Query: "FACULTY"})
	if err != nil || len(query) != 1 {
		t.Fatalf("query filtering failed: %+v %v", query, err)
	}
}

func TestUpdateAndDeactivateUser(t *testing.T) {
	service := NewService(NewMemoryRepository())
	ctx := context.Background()
	created, err := service.Create(ctx, RoleSuperAdmin, CreateInput{Email: "user@example.com", FullName: "Original", Role: RoleStudent}, "password1")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.Update(ctx, RoleHOD, created.ID, UpdateInput{FullName: "Updated", Role: RoleFaculty, DepartmentID: 3})
	if err != nil || updated.FullName != "Updated" || updated.DepartmentID != 3 {
		t.Fatalf("unexpected update: %+v %v", updated, err)
	}
	deactivated, err := service.Deactivate(ctx, RoleDepartmentAdmin, created.ID)
	if err != nil || deactivated.Active {
		t.Fatalf("unexpected deactivation: %+v %v", deactivated, err)
	}
}

func TestRolePermissions(t *testing.T) {
	if !CanCreate(RoleSuperAdmin) || !CanCreate(RoleDepartmentAdmin) || CanCreate(RoleFaculty) {
		t.Fatal("create permissions are incorrect")
	}
	if !CanUpdate(RoleHOD) || CanUpdate(RoleStudent) {
		t.Fatal("update permissions are incorrect")
	}
	if !CanDeactivate(RoleSuperAdmin) || CanDeactivate(RoleHOD) {
		t.Fatal("deactivate permissions are incorrect")
	}
}

func TestUserManagementBoundaries(t *testing.T) {
	super := User{Role: RoleSuperAdmin}
	admin := User{Role: RoleDepartmentAdmin}
	faculty := User{Role: RoleFaculty}
	student := User{Role: RoleStudent}
	if !super.CanBeManagedBy(RoleSuperAdmin) {
		t.Fatal("super admin should manage all")
	}
	if admin.CanBeManagedBy(RoleDepartmentAdmin) {
		t.Fatal("department admin should not manage another department admin in this policy")
	}
	if !faculty.CanBeManagedBy(RoleHOD) || !student.CanBeManagedBy(RoleHOD) {
		t.Fatal("HOD should manage faculty and students")
	}
	if student.CanBeManagedBy(RoleStudent) {
		t.Fatal("student should not manage users")
	}
}

func TestFilterPagination(t *testing.T) {
	service := NewService(NewMemoryRepository())
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		input := CreateInput{Email: "user" + string(rune('a'+i)) + "@example.com", FullName: "User", Role: RoleStudent}
		if _, err := service.Create(ctx, RoleSuperAdmin, input, "password1"); err != nil {
			t.Fatal(err)
		}
	}
	result, err := service.List(ctx, Filter{Limit: 2, Offset: 2})
	if err != nil || len(result) != 2 {
		t.Fatalf("pagination failed: %+v %v", result, err)
	}
}

func TestRoleValidation(t *testing.T) {
	roles := []Role{RoleSuperAdmin, RoleDepartmentAdmin, RoleHOD, RoleFaculty, RoleStudent, RoleFacilityManager}
	for _, role := range roles {
		if !role.Valid() {
			t.Fatalf("role %q should be valid", role)
		}
	}
	if Role("unknown").Valid() {
		t.Fatal("unknown role should be invalid")
	}
}
