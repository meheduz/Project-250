// Package faculty serves teachers' workload limits and availability.
package faculty

import (
	"net/http"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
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
}

// owner returns the teacher in the path if the caller may act for them.
func owner(c *gin.Context) (string, bool) {
	user := c.Param("user")
	if user != httpx.UserID(c) && !httpx.Is(c, httpx.Schedulers) {
		httpx.Fail(c, httpx.Forbidden("you can only manage your own availability"))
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
