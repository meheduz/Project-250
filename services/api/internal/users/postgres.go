package users

import (
	"context"
	"errors"

	"campusflow/services/api/internal/store/dbgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// PostgresRepository stores users in PostgreSQL.
type PostgresRepository struct{ q *dbgen.Queries }

func NewPostgresRepository(db dbgen.DBTX) *PostgresRepository {
	return &PostgresRepository{q: dbgen.New(db)}
}

func uuidText(id pgtype.UUID) string {
	value, _ := id.Value()
	text, _ := value.(string)
	return text
}

func parseUUID(id string) (pgtype.UUID, bool) {
	var value pgtype.UUID
	return value, value.Scan(id) == nil && value.Valid
}

func optionalInt(value int64) pgtype.Int8 { return pgtype.Int8{Int64: value, Valid: value != 0} }

func mapError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return ErrConflict
	case errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == "users_department_id_fkey":
		return ErrUnknownDepartment
	}
	return err
}

func (r *PostgresRepository) Create(ctx context.Context, user User, passwordHash string) (User, error) {
	row, err := r.q.CreateUser(ctx, dbgen.CreateUserParams{
		Email:        user.Email,
		FullName:     user.FullName,
		Role:         string(user.Role),
		DepartmentID: optionalInt(user.DepartmentID),
		PasswordHash: passwordHash,
	})
	if err != nil {
		return User{}, mapError(err)
	}
	user.ID = uuidText(row.ID)
	user.Active = row.IsActive
	user.CreatedAt = row.CreatedAt.Time
	user.UpdatedAt = row.UpdatedAt.Time
	return user.PublicCopy(), nil
}

func (r *PostgresRepository) Get(ctx context.Context, id string) (User, error) {
	uuid, ok := parseUUID(id)
	if !ok {
		return User{}, ErrNotFound
	}
	row, err := r.q.GetUser(ctx, uuid)
	if err != nil {
		return User{}, mapError(err)
	}
	return User{
		ID: uuidText(row.ID), Email: row.Email, FullName: row.FullName, Role: Role(row.Role),
		DepartmentID: row.DepartmentID.Int64, Active: row.IsActive,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time, TokenVersion: int(row.TokenVersion),
	}.PublicCopy(), nil
}

func (r *PostgresRepository) FindByEmail(ctx context.Context, email string) (User, string, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		return User{}, "", mapError(err)
	}
	return User{
		ID: uuidText(row.ID), Email: row.Email, FullName: row.FullName, Role: Role(row.Role),
		DepartmentID: row.DepartmentID.Int64, Active: row.IsActive,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time, TokenVersion: int(row.TokenVersion),
	}.PublicCopy(), row.PasswordHash, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter Filter) ([]User, error) {
	filter = filter.Normalize()
	params := dbgen.ListUsersParams{
		Role:         pgtype.Text{String: string(filter.Role), Valid: filter.Role != ""},
		DepartmentID: optionalInt(filter.DepartmentID),
		Query:        pgtype.Text{String: filter.Query, Valid: filter.Query != ""},
		RowLimit:     int32(filter.Limit),
		RowOffset:    int32(filter.Offset),
	}
	if filter.Active != nil {
		params.Active = pgtype.Bool{Bool: *filter.Active, Valid: true}
	}
	rows, err := r.q.ListUsers(ctx, params)
	if err != nil {
		return nil, err
	}
	result := make([]User, 0, len(rows))
	for _, row := range rows {
		result = append(result, User{
			ID: uuidText(row.ID), Email: row.Email, FullName: row.FullName, Role: Role(row.Role),
			DepartmentID: row.DepartmentID.Int64, Active: row.IsActive,
			CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		}.PublicCopy())
	}
	return result, nil
}

func (r *PostgresRepository) Update(ctx context.Context, id string, user User, _ string) (User, error) {
	uuid, ok := parseUUID(id)
	if !ok {
		return User{}, ErrNotFound
	}
	row, err := r.q.UpdateUser(ctx, dbgen.UpdateUserParams{
		ID:           uuid,
		FullName:     user.FullName,
		Role:         string(user.Role),
		DepartmentID: optionalInt(user.DepartmentID),
		IsActive:     user.Active,
	})
	if err != nil {
		return User{}, mapError(err)
	}
	user.ID = id
	user.CreatedAt = row.CreatedAt.Time
	user.UpdatedAt = row.UpdatedAt.Time
	return user.PublicCopy(), nil
}

func (r *PostgresRepository) SetPassword(ctx context.Context, id, hash string) error {
	uuid, ok := parseUUID(id)
	if !ok {
		return ErrNotFound
	}
	rows, err := r.q.SetPassword(ctx, dbgen.SetPasswordParams{ID: uuid, PasswordHash: hash})
	if err == nil && rows == 0 {
		return ErrNotFound
	}
	return mapError(err)
}
