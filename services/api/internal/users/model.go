package users

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidUser   = errors.New("invalid user")
	ErrEmailRequired = errors.New("email is required")
	ErrNameRequired  = errors.New("full name is required")
	ErrRoleRequired  = errors.New("role is required")
	ErrEmailInvalid  = errors.New("email is invalid")

	ErrPasswordTooShort  = errors.New("password must contain at least eight characters")
	ErrPasswordTooLong   = errors.New("password must be at most 72 bytes")
	ErrUnknownDepartment = errors.New("department does not exist")
	ErrWrongPassword     = errors.New("the current password is wrong")
)

type Role string

const (
	RoleSuperAdmin      Role = "super_admin"
	RoleDepartmentAdmin Role = "department_admin"
	RoleHOD             Role = "hod"
	RoleFaculty         Role = "faculty"
	RoleStudent         Role = "student"
	RoleFacilityManager Role = "facility_manager"
)

func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleDepartmentAdmin, RoleHOD, RoleFaculty, RoleStudent, RoleFacilityManager:
		return true
	}
	return false
}

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	FullName     string    `json:"full_name"`
	Role         Role      `json:"role"`
	DepartmentID int64     `json:"department_id,omitempty"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// TokenVersion changes with the password, ending earlier sessions.
	TokenVersion int `json:"-"`
}

type CreateInput struct {
	Email        string `json:"email"`
	FullName     string `json:"full_name"`
	Role         Role   `json:"role"`
	DepartmentID int64  `json:"department_id"`
}
type UpdateInput struct {
	FullName     string `json:"full_name"`
	Role         Role   `json:"role"`
	DepartmentID int64  `json:"department_id"`
	Active       *bool  `json:"active"`
}

func (input CreateInput) Normalize() CreateInput {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.FullName = strings.TrimSpace(input.FullName)
	return input
}
func (input UpdateInput) Normalize() UpdateInput {
	input.FullName = strings.TrimSpace(input.FullName)
	return input
}

func (input CreateInput) Validate() error {
	input = input.Normalize()
	if input.Email == "" {
		return ErrEmailRequired
	}
	if !strings.Contains(input.Email, "@") {
		return ErrEmailInvalid
	}
	if input.FullName == "" {
		return ErrNameRequired
	}
	if !input.Role.Valid() {
		return ErrRoleRequired
	}
	return nil
}

func (input UpdateInput) Validate() error {
	input = input.Normalize()
	if input.FullName == "" {
		return ErrNameRequired
	}
	if !input.Role.Valid() {
		return ErrRoleRequired
	}
	return nil
}

func CanCreate(role Role) bool { return role == RoleSuperAdmin || role == RoleDepartmentAdmin }
func CanUpdate(role Role) bool {
	return role == RoleSuperAdmin || role == RoleDepartmentAdmin || role == RoleHOD
}
func CanDeactivate(role Role) bool { return role == RoleSuperAdmin || role == RoleDepartmentAdmin }

func (u User) CanBeManagedBy(actor Role) bool {
	if actor == RoleSuperAdmin {
		return true
	}
	if actor == RoleDepartmentAdmin {
		return u.Role != RoleSuperAdmin && u.Role != RoleDepartmentAdmin
	}
	if actor == RoleHOD {
		return u.Role == RoleFaculty || u.Role == RoleStudent
	}
	return false
}

// CanAssign reports whether actor may give an account this role: only roles
// whose accounts the actor could also manage.
func CanAssign(actor, role Role) bool { return User{Role: role}.CanBeManagedBy(actor) }

func (u User) PublicCopy() User {
	u.UpdatedAt = u.UpdatedAt.UTC()
	u.CreatedAt = u.CreatedAt.UTC()
	return u
}

type Filter struct {
	Query        string
	Role         Role
	DepartmentID int64
	Active       *bool
	Limit        int
	Offset       int
}

func (f Filter) Normalize() Filter {
	f.Query = strings.TrimSpace(strings.ToLower(f.Query))
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 25
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return f
}

func (f Filter) Matches(user User) bool {
	f = f.Normalize()
	if f.Role != "" && user.Role != f.Role {
		return false
	}
	if f.DepartmentID != 0 && user.DepartmentID != f.DepartmentID {
		return false
	}
	if f.Active != nil && user.Active != *f.Active {
		return false
	}
	if f.Query != "" && !strings.Contains(strings.ToLower(user.Email), f.Query) && !strings.Contains(strings.ToLower(user.FullName), f.Query) {
		return false
	}
	return true
}
