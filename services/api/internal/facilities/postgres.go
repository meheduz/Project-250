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
	// Location is the campus time zone, in which timetable periods are
	// given. Nil means UTC.
	Location *time.Location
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

func uuidText(value pgtype.UUID) string {
	raw, _ := value.Value()
	text, _ := raw.(string)
	return text
}

func facility(id int64, name, code string, capacity int32, laboratory, active bool) Facility {
	return Facility{ID: id, Name: name, Code: code, Capacity: int(capacity), Laboratory: laboratory, Active: active}
}

// reservationRow is the column set every reservation query returns.
type reservationRow struct {
	ID         int64
	FacilityID int64
	ReservedBy pgtype.UUID
	StartsAt   pgtype.Timestamptz
	EndsAt     pgtype.Timestamptz
	Purpose    string
	Status     string
}

func reservationFrom(row reservationRow) Reservation {
	return Reservation{
		ID: row.ID, FacilityID: row.FacilityID, ReservedBy: uuidText(row.ReservedBy),
		StartsAt: row.StartsAt.Time.UTC(), EndsAt: row.EndsAt.Time.UTC(), Purpose: row.Purpose, Status: row.Status,
	}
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
	var row dbgen.CreateReservationRow
	err := pgx.BeginFunc(ctx, p.db, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		if _, err := q.LockFacility(ctx, item.FacilityID); err != nil {
			return err
		}
		if err := p.checkClasses(ctx, q, item); err != nil {
			return err
		}
		var err error
		row, err = q.CreateReservation(ctx, dbgen.CreateReservationParams{
			FacilityID: item.FacilityID, ReservedBy: user,
			StartsAt: timestamp(item.StartsAt), EndsAt: timestamp(item.EndsAt), Purpose: item.Purpose, Status: item.Status,
		})
		return err
	})
	if err != nil {
		return Reservation{}, mapError(err)
	}
	return reservationFrom(reservationRow(row)), nil
}

// maxClassCheckDays bounds how many days of a long booking are checked
// against the timetable; a booking longer than that is checked for its first
// days only.
const maxClassCheckDays = 31

// checkClasses refuses a booking that overlaps a class the published
// timetable puts in the same room.
func (p *PostgresStore) checkClasses(ctx context.Context, q *dbgen.Queries, item Reservation) error {
	clash, err := ClassClash(p.Location, item.StartsAt, item.EndsAt, func(at ClassTime) (bool, error) {
		return q.ClassInRoom(ctx, dbgen.ClassInRoomParams{
			Day: at.Day, FacilityID: item.FacilityID, Weekday: at.Weekday, StartMinute: at.StartMinute, EndMinute: at.EndMinute,
		})
	})
	if err != nil {
		return err
	}
	if clash {
		return ErrClassClash
	}
	return nil
}

// ClassTime is one campus day of a booking: the date, its weekday
// (1 = Monday) and the minutes of that day the booking covers.
type ClassTime struct {
	Day                    pgtype.Date
	Weekday                int32
	StartMinute, EndMinute int32
}

// ClassClash splits [start, end) into campus days and asks clash about each
// until one reports a class. Timetable periods repeat every week of the term,
// in campus time, so each day the booking touches is checked. A nil location
// means UTC.
func ClassClash(location *time.Location, start, end time.Time, clash func(ClassTime) (bool, error)) (bool, error) {
	if location == nil {
		location = time.UTC
	}
	start, end = start.In(location), end.In(location)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, location)
	for i := 0; i < maxClassCheckDays && day.Before(end); i++ {
		next := day.AddDate(0, 0, 1)
		from, until := 0, 24*60
		if start.After(day) {
			from = start.Hour()*60 + start.Minute()
		}
		if end.Before(next) {
			until = end.Hour()*60 + end.Minute()
			if end.Second() > 0 || end.Nanosecond() > 0 {
				until++
			}
		}
		weekday := int32(day.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		found, err := clash(ClassTime{
			Day:         pgtype.Date{Time: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC), Valid: true},
			Weekday:     weekday,
			StartMinute: int32(from),
			EndMinute:   int32(until),
		})
		if err != nil || found {
			return found, err
		}
		day = next
	}
	return false, nil
}

func (p *PostgresStore) GetReservation(ctx context.Context, id int64) (Reservation, error) {
	row, err := p.q.GetReservation(ctx, id)
	if err != nil {
		return Reservation{}, mapError(err)
	}
	return reservationFrom(reservationRow(row)), nil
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
		result = append(result, reservationFrom(reservationRow(row)))
	}
	return result, nil
}

func (p *PostgresStore) ApproveReservation(ctx context.Context, id int64, approver string) (Reservation, error) {
	var by pgtype.UUID
	if err := by.Scan(approver); err != nil || !by.Valid {
		return Reservation{}, ErrInvalid
	}
	row, err := p.q.ApproveReservation(ctx, dbgen.ApproveReservationParams{ID: id, DecidedBy: by})
	if errors.Is(err, pgx.ErrNoRows) {
		// Either no such booking or one already approved.
		if _, getErr := p.GetReservation(ctx, id); getErr != nil {
			return Reservation{}, getErr
		}
		return Reservation{}, ErrDecided
	}
	if err != nil {
		return Reservation{}, mapError(err)
	}
	return reservationFrom(reservationRow(row)), nil
}

// requestRow is what the booking-request lists return.
type requestRow struct {
	reservationRow
	FacilityName, FacilityCode, RequesterName string
}

func requests(rows []requestRow) []Reservation {
	result := make([]Reservation, 0, len(rows))
	for _, row := range rows {
		item := reservationFrom(row.reservationRow)
		item.FacilityName, item.FacilityCode, item.RequesterName = row.FacilityName, row.FacilityCode, row.RequesterName
		result = append(result, item)
	}
	return result
}

func (p *PostgresStore) ListPending(ctx context.Context) ([]Reservation, error) {
	rows, err := p.q.ListPendingReservations(ctx)
	if err != nil {
		return nil, err
	}
	converted := make([]requestRow, 0, len(rows))
	for _, row := range rows {
		converted = append(converted, requestRow{reservationRow{row.ID, row.FacilityID, row.ReservedBy, row.StartsAt, row.EndsAt, row.Purpose, row.Status}, row.FacilityName, row.FacilityCode, row.RequesterName})
	}
	return requests(converted), nil
}

func (p *PostgresStore) ListUserReservations(ctx context.Context, user string) ([]Reservation, error) {
	var id pgtype.UUID
	if err := id.Scan(user); err != nil || !id.Valid {
		return nil, ErrInvalid
	}
	rows, err := p.q.ListUserReservations(ctx, id)
	if err != nil {
		return nil, err
	}
	converted := make([]requestRow, 0, len(rows))
	for _, row := range rows {
		converted = append(converted, requestRow{reservationRow{row.ID, row.FacilityID, row.ReservedBy, row.StartsAt, row.EndsAt, row.Purpose, row.Status}, row.FacilityName, row.FacilityCode, row.RequesterName})
	}
	return requests(converted), nil
}
