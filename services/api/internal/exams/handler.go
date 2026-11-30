// Package exams schedules examinations and allocates their rooms.
package exams

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"campusflow/services/api/internal/facilities"
	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/notifications"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool   *pgxpool.Pool
	q      *dbgen.Queries
	notify *notifications.Notifier
	// location is the campus time zone the timetable's periods are in.
	location *time.Location
}

func NewHandler(pool *pgxpool.Pool, notify *notifications.Notifier, location *time.Location) *Handler {
	return &Handler{pool: pool, q: dbgen.New(pool), notify: notify, location: location}
}

// Routes shows published exams to everyone and drafts to schedulers.
// Publishing needs an admin.
func (h *Handler) Routes(router *gin.RouterGroup, scheduler, admin gin.HandlerFunc) {
	router.GET("/exams", h.list)
	router.POST("/exams", scheduler, h.create)
	router.POST("/exams/allocate", scheduler, h.allocate)
	router.POST("/exams/:id/publish", admin, h.publish)
	router.POST("/exams/:id/cancel", scheduler, h.cancel)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.q.ListExams(c.Request.Context(), !httpx.Is(c, httpx.Schedulers))
	httpx.Reply(c, http.StatusOK, items, err)
}

type input struct {
	OfferingID int64     `json:"offering_id" binding:"required,min=1"`
	FacilityID int64     `json:"facility_id" binding:"required,min=1"`
	StartsAt   time.Time `json:"starts_at" binding:"required"`
	EndsAt     time.Time `json:"ends_at" binding:"required"`
}

func (h *Handler) allocate(c *gin.Context) {
	in, ok := httpx.Bind[input](c)
	if !ok {
		return
	}
	if !in.EndsAt.After(in.StartsAt) || in.StartsAt.Before(time.Now()) {
		httpx.Fail(c, httpx.Invalid("an exam must start in the future and end after it starts"))
		return
	}
	in.FacilityID = 0
	item, err := h.schedule(c.Request.Context(), httpx.UserID(c), in)
	httpx.Reply(c, http.StatusCreated, item, err)
}

func (h *Handler) create(c *gin.Context) {
	in, ok := httpx.Bind[input](c)
	if !ok {
		return
	}
	if !in.EndsAt.After(in.StartsAt) || in.StartsAt.Before(time.Now()) {
		httpx.Fail(c, httpx.Invalid("an exam must start in the future and end after it starts"))
		return
	}
	item, err := h.schedule(c.Request.Context(), httpx.UserID(c), in)
	httpx.Reply(c, http.StatusCreated, item, err)
}

// roomClass reports whether the published timetable has a class in the room
// during [start, end).
func (h *Handler) roomClass(ctx context.Context, q *dbgen.Queries, room int64, start, end time.Time) (bool, error) {
	return facilities.ClassClash(h.location, start, end, func(at facilities.ClassTime) (bool, error) {
		return q.ClassInRoom(ctx, dbgen.ClassInRoomParams{
			Day: at.Day, FacilityID: room, Weekday: at.Weekday, StartMinute: at.StartMinute, EndMinute: at.EndMinute,
		})
	})
}

// schedule books the room and records the exam in one transaction.
func (h *Handler) schedule(ctx context.Context, actor string, in input) (dbgen.CreateExamRow, error) {
	var exam dbgen.CreateExamRow
	var user pgtype.UUID
	if err := user.Scan(actor); err != nil {
		return exam, err
	}
	starts := pgtype.Timestamptz{Time: in.StartsAt, Valid: true}
	ends := pgtype.Timestamptz{Time: in.EndsAt, Valid: true}
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		candidate, err := q.ExamCandidate(ctx, in.OfferingID)
		if err == pgx.ErrNoRows {
			return httpx.Invalid("the offering does not exist")
		}
		if err != nil {
			return err
		}
		facilityID := in.FacilityID
		if facilityID == 0 {
			// The smallest suitable room with no booking and no class then.
			rooms, err := q.ExamRooms(ctx, dbgen.ExamRoomsParams{Students: candidate.StudentCount, StartsAt: starts, EndsAt: ends})
			if err != nil {
				return err
			}
			for _, room := range rooms {
				clash, err := h.roomClass(ctx, q, room, in.StartsAt, in.EndsAt)
				if err != nil {
					return err
				}
				if !clash {
					facilityID = room
					break
				}
			}
			if facilityID == 0 {
				return httpx.Conflict("no suitable room is free for this exam")
			}
		} else {
			clash, err := h.roomClass(ctx, q, facilityID, in.StartsAt, in.EndsAt)
			if err != nil {
				return err
			}
			if clash {
				return httpx.Conflict("the room has a class at that time in the published timetable")
			}
		}
		// The section cannot sit an exam during one of its own classes.
		clash, err := facilities.ClassClash(h.location, in.StartsAt, in.EndsAt, func(at facilities.ClassTime) (bool, error) {
			return q.SectionClassAt(ctx, dbgen.SectionClassAtParams{
				Day: at.Day, SectionID: candidate.SectionID, Weekday: at.Weekday, StartMinute: at.StartMinute, EndMinute: at.EndMinute,
			})
		})
		if err != nil {
			return err
		}
		if clash {
			return httpx.Conflict("the section has a class at that time in the published timetable")
		}
		if _, err := q.LockFacility(ctx, facilityID); err != nil {
			if err == pgx.ErrNoRows {
				return httpx.Invalid("the room does not exist")
			}
			return err
		}
		room, err := q.GetFacility(ctx, facilityID)
		if err != nil {
			return err
		}
		if !room.IsActive || room.Capacity < candidate.StudentCount {
			return httpx.Conflict(fmt.Sprintf("%s cannot seat the section's %d students", room.Name, candidate.StudentCount))
		}
		booking, err := q.CreateReservation(ctx, dbgen.CreateReservationParams{
			FacilityID: facilityID, ReservedBy: user, StartsAt: starts, EndsAt: ends, Purpose: "Exam: " + candidate.CourseCode, Status: "approved",
		})
		if err != nil {
			return err
		}
		exam, err = q.CreateExam(ctx, dbgen.CreateExamParams{
			OfferingID: in.OfferingID, SectionID: candidate.SectionID, FacilityID: facilityID,
			ReservationID: booking.ID, StartsAt: starts, EndsAt: ends, CreatedBy: actor,
		})
		return err
	})
	return exam, err
}

func (h *Handler) publish(c *gin.Context) {
	h.change(c, func(ctx context.Context, q *dbgen.Queries, exam dbgen.GetExamRow) (bool, error) {
		if exam.Status != "draft" {
			return false, httpx.Conflict("only a draft exam can be published")
		}
		return true, q.PublishExam(ctx, exam.ID)
	}, "Exam published")
}

func (h *Handler) cancel(c *gin.Context) {
	h.change(c, func(ctx context.Context, q *dbgen.Queries, exam dbgen.GetExamRow) (bool, error) {
		published := exam.Status == "published"
		switch {
		case exam.Status == "cancelled":
			return false, httpx.Conflict("the exam is already cancelled")
		case published && !httpx.Is(c, httpx.Admins):
			return false, httpx.Forbidden("only an admin can cancel a published exam")
		}
		// The exam stops pointing at the booking before the booking goes.
		if err := q.CancelExam(ctx, exam.ID); err != nil {
			return false, err
		}
		_, err := q.DeleteReservation(ctx, exam.ReservationID.Int64)
		// Nobody was told about a draft, so nobody is told it is gone.
		return published, err
	}, "Exam cancelled")
}

// change applies one status change to a locked exam, then tells the people
// concerned if apply says so.
func (h *Handler) change(c *gin.Context, apply func(context.Context, *dbgen.Queries, dbgen.GetExamRow) (bool, error), title string) {
	id, ok := httpx.ID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var exam dbgen.GetExamRow
	var announce bool
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		var err error
		if exam, err = q.GetExam(ctx, id); err != nil {
			return err
		}
		announce, err = apply(ctx, q, exam)
		return err
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if announce {
		h.announce(ctx, exam, title)
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) announce(ctx context.Context, exam dbgen.GetExamRow, title string) {
	candidate, err := h.q.ExamCandidate(ctx, exam.OfferingID)
	if err != nil {
		return
	}
	users, err := h.q.ExamAudience(ctx, exam.OfferingID)
	if err != nil {
		return
	}
	message := fmt.Sprintf("%s on %s. See the Exams page.", candidate.CourseCode, exam.StartsAt.Time.UTC().Format("2 Jan 2006 15:04 UTC"))
	h.notify.Send(ctx, "exam", title, message, users...)
}
