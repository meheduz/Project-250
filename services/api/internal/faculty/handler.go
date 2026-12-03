// Package faculty serves teachers' workload limits and availability.
package faculty

import (
	"errors"
	"net/http"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct{ q *dbgen.Queries }

func NewHandler(db dbgen.DBTX) *Handler { return &Handler{q: dbgen.New(db)} }

// Routes lets teachers manage their own availability; scheduler guards the
// staff list and workload limits.
func (h *Handler) Routes(router *gin.RouterGroup, scheduler gin.HandlerFunc) {
	router.GET("/faculty", scheduler, httpx.List(h.q.ListFaculty))
	router.PUT("/faculty/:user/workload", scheduler, h.setWorkload)
	router.PUT("/departments/:id/workload", scheduler, h.setDepartmentWorkload)
	router.GET("/faculty/:user/availability", h.list)
	router.POST("/faculty/:user/availability", h.add)
	router.DELETE("/faculty/:user/availability/:id", h.remove)
	router.GET("/faculty/:user/preferences", h.preference)
	router.PUT("/faculty/:user/preferences", h.setPreference)
	router.DELETE("/faculty/:user/preferences", h.clearPreference)
}

// preference returns the teacher's soft preferences, or null when none are set.
func (h *Handler) preference(c *gin.Context) {
	user, ok := owner(c)
	if !ok {
		return
	}
	item, err := h.q.GetPreference(c.Request.Context(), user)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	httpx.Reply(c, http.StatusOK, item, err)
}

// setPreference records which days and hours a teacher would rather teach.
// The timetable solver treats them as soft: it may break them, at a cost of
// weight points per class.
func (h *Handler) setPreference(c *gin.Context) {
	user, ok := owner(c)
	if !ok {
		return
	}
	in, ok := httpx.Bind[struct {
		PreferredWeekdays []int16 `json:"preferred_weekdays" binding:"max=7,unique,dive,min=1,max=7"`
		PreferredStart    *int32  `json:"preferred_start" binding:"omitempty,min=0,max=1439"`
		PreferredEnd      *int32  `json:"preferred_end" binding:"omitempty,min=1,max=1440"`
		Weight            int32   `json:"weight" binding:"omitempty,min=1,max=10"`
	}](c)
	if !ok {
		return
	}
	if (in.PreferredStart == nil) != (in.PreferredEnd == nil) {
		httpx.Fail(c, httpx.Invalid("give both a start and an end for preferred hours, or neither"))
		return
	}
	if in.PreferredStart != nil && *in.PreferredEnd <= *in.PreferredStart {
		httpx.Fail(c, httpx.Invalid("preferred hours must end after they start"))
		return
	}
	if in.Weight == 0 {
		in.Weight = 1
	}
	params := dbgen.SetPreferenceParams{UserID: user, PreferredWeekdays: in.PreferredWeekdays, Weight: in.Weight}
	if params.PreferredWeekdays == nil {
		params.PreferredWeekdays = []int16{}
	}
	if in.PreferredStart != nil {
		params.PreferredStart = pgtype.Int4{Int32: *in.PreferredStart, Valid: true}
		params.PreferredEnd = pgtype.Int4{Int32: *in.PreferredEnd, Valid: true}
	}
	item, err := h.q.SetPreference(c.Request.Context(), params)
	httpx.Reply(c, http.StatusOK, item, err)
}

func (h *Handler) clearPreference(c *gin.Context) {
	if user, ok := owner(c); ok {
		_, err := h.q.ClearPreference(c.Request.Context(), user)
		httpx.Done(c, 1, err)
	}
}

// owner returns the teacher in the path if the caller may act for them.
func owner(c *gin.Context) (string, bool) {
	user := c.Param("user")
	if user != httpx.UserID(c) && !httpx.Is(c, httpx.Schedulers) {
		httpx.Fail(c, httpx.Forbidden("you can only manage your own availability and preferences"))
		return "", false
	}
	return user, true
}

func (h *Handler) setWorkload(c *gin.Context) {
	in, ok := httpx.Bind[struct {
		MaxWeeklySessions int32 `json:"max_weekly_sessions" binding:"required,min=1,max=60"`
	}](c)
	if !ok {
		return
	}
	err := h.q.SetMaxSessions(c.Request.Context(), dbgen.SetMaxSessionsParams{UserID: c.Param("user"), MaxWeeklySessions: in.MaxWeeklySessions})
	httpx.Done(c, 1, err)
}

// setDepartmentWorkload sets or, with null, clears the most weekly sessions
// any teacher in a department may be given. Super admins may set it for any
// department; department admins and heads of department for their own.
func (h *Handler) setDepartmentWorkload(c *gin.Context) {
	id, ok := httpx.ID(c, "id")
	if !ok {
		return
	}
	in, ok := httpx.Bind[struct {
		MaxWeeklySessions *int32 `json:"max_weekly_sessions" binding:"omitempty,min=1,max=60"`
	}](c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	if c.GetString("role") != "super_admin" {
		own, err := h.q.UserDepartment(ctx, httpx.UserID(c))
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		if own != id {
			httpx.Fail(c, httpx.Forbidden("you can only set the limit for your own department"))
			return
		}
	}
	limit := pgtype.Int4{}
	if in.MaxWeeklySessions != nil {
		limit = pgtype.Int4{Int32: *in.MaxWeeklySessions, Valid: true}
	}
	rows, err := h.q.SetDepartmentMaxSessions(ctx, dbgen.SetDepartmentMaxSessionsParams{ID: id, MaxWeeklySessions: limit})
	httpx.Done(c, rows, err)
}

func (h *Handler) list(c *gin.Context) {
	if user, ok := owner(c); ok {
		items, err := h.q.ListAvailability(c.Request.Context(), user)
		httpx.Reply(c, http.StatusOK, items, err)
	}
}

func (h *Handler) add(c *gin.Context) {
	user, ok := owner(c)
	if !ok {
		return
	}
	in, ok := httpx.Bind[struct {
		Weekday     int16 `json:"weekday" binding:"required,min=1,max=7"`
		StartMinute int32 `json:"start_minute" binding:"min=0,max=1439"`
		EndMinute   int32 `json:"end_minute" binding:"required,gtfield=StartMinute,max=1440"`
	}](c)
	if !ok {
		return
	}
	item, err := h.q.AddAvailability(c.Request.Context(), dbgen.AddAvailabilityParams{UserID: user, Weekday: in.Weekday, StartMinute: in.StartMinute, EndMinute: in.EndMinute})
	httpx.Reply(c, http.StatusCreated, item, err)
}

func (h *Handler) remove(c *gin.Context) {
	user, ok := owner(c)
	if !ok {
		return
	}
	if id, ok := httpx.ID(c, "id"); ok {
		rows, err := h.q.RemoveAvailability(c.Request.Context(), dbgen.RemoveAvailabilityParams{ID: id, UserID: user})
		httpx.Done(c, rows, err)
	}
}
