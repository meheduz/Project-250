package facilities

import (
	"context"
	"errors"
	"time"

	"campusflow/services/api/internal/store/dbgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// DB is a connection pool that can start transactions, such as *pgxpool.Pool.
type DB interface {
	dbgen.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// PostgresStore keeps facilities and reservations in PostgreSQL. Overlapping
// reservations are rejected by the facility_reservations_no_overlap constraint.
type PostgresStore struct {
	db DB
	q  *dbgen.Queries
}

func NewPostgresStore(db DB) *PostgresStore { return &PostgresStore{db: db, q: dbgen.New(db)} }

func mapError(err error) error {
	var pgErr *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505": // unique_violation: facility code
		return ErrDuplicate
	case "23P01": // exclusion_violation: overlapping reservation
		return ErrConflict
	case "23503": // foreign_key_violation
		if pgErr.ConstraintName == "exams_reservation_fkey" {
			return ErrExamBooking
		}
		if pgErr.ConstraintName == "facility_reservations_facility_id_fkey" {
			return ErrNotFound
		}
		return ErrInvalid
	case "23514": // check_violation
		return ErrInvalid
	}
	return err
}

func facility(id int64, name, code string, capacity int32, laboratory, active bool) Facility {
	return Facility{ID: id, Name: name, Code: code, Capacity: int(capacity), Laboratory: laboratory, Active: active}
}

func reservationFrom(row dbgen.FacilityReservation) Reservation {
	value, _ := row.ReservedBy.Value()
	user, _ := value.(string)
	return Reservation{ID: row.ID, FacilityID: row.FacilityID, ReservedBy: user, StartsAt: row.StartsAt.Time.UTC(), EndsAt: row.EndsAt.Time.UTC(), Purpose: row.Purpose}
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func (p *PostgresStore) CreateFacility(ctx context.Context, item Facility) (Facility, error) {
	row, err := p.q.CreateFacility(ctx, dbgen.CreateFacilityParams{Name: item.Name, Code: item.Code, Capacity: int32(item.Capacity), IsLaboratory: item.Laboratory})
	if err != nil {
		return Facility{}, mapError(err)
	}
	return facility(row.ID, row.Name, row.Code, row.Capacity, row.IsLaboratory, row.IsActive), nil
}

func (p *PostgresStore) GetFacility(ctx context.Context, id int64) (Facility, error) {
	row, err := p.q.GetFacility(ctx, id)
	if err != nil {
		return Facility{}, mapError(err)
	}
	return facility(row.ID, row.Name, row.Code, row.Capacity, row.IsLaboratory, row.IsActive), nil
}

func (p *PostgresStore) ListFacilities(ctx context.Context) ([]Facility, error) {
	rows, err := p.q.ListFacilities(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Facility, 0, len(rows))
	for _, row := range rows {
		result = append(result, facility(row.ID, row.Name, row.Code, row.Capacity, row.IsLaboratory, row.IsActive))
	}
	return result, nil
}

func (p *PostgresStore) UpdateFacility(ctx context.Context, item Facility) (Facility, error) {
	row, err := p.q.UpdateFacility(ctx, dbgen.UpdateFacilityParams{
		ID: item.ID, Name: item.Name, Code: item.Code, Capacity: int32(item.Capacity),
		IsLaboratory: item.Laboratory, IsActive: item.Active,
	})
	if err != nil {
		return Facility{}, mapError(err)
	}
	return facility(row.ID, row.Name, row.Code, row.Capacity, row.IsLaboratory, row.IsActive), nil
}

func (p *PostgresStore) CreateReservation(ctx context.Context, item Reservation) (Reservation, error) {
	var user pgtype.UUID
	if err := user.Scan(item.ReservedBy); err != nil || !user.Valid {
		return Reservation{}, ErrInvalid
	}
	// Lock the facility row so bookings of one facility are made one at a
	// time; concurrent inserts checked only by the constraint can deadlock.
	var row dbgen.FacilityReservation
	err := pgx.BeginFunc(ctx, p.db, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		if _, err := q.LockFacility(ctx, item.FacilityID); err != nil {
			return err
		}
		var err error
		row, err = q.CreateReservation(ctx, dbgen.CreateReservationParams{
			FacilityID: item.FacilityID, ReservedBy: user,
			StartsAt: timestamp(item.StartsAt), EndsAt: timestamp(item.EndsAt), Purpose: item.Purpose,
		})
		return err
	})
	if err != nil {
		return Reservation{}, mapError(err)
	}
	return reservationFrom(row), nil
}

func (p *PostgresStore) GetReservation(ctx context.Context, id int64) (Reservation, error) {
	row, err := p.q.GetReservation(ctx, id)
	if err != nil {
		return Reservation{}, mapError(err)
	}
	return reservationFrom(row), nil
}

func (p *PostgresStore) DeleteReservation(ctx context.Context, id int64) error {
	deleted, err := p.q.DeleteReservation(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresStore) ListReservations(ctx context.Context, facilityID int64, from, to time.Time) ([]Reservation, error) {
	rows, err := p.q.ListReservations(ctx, dbgen.ListReservationsParams{FacilityID: facilityID, Since: timestamp(from), Until: timestamp(to)})
	if err != nil {
		return nil, err
	}
	result := make([]Reservation, 0, len(rows))
	for _, row := range rows {
		result = append(result, reservationFrom(row))
	}
	return result, nil
}
