// Package maintenance tracks repair requests for rooms.
package maintenance

import (
	"context"
	"net/http"
	"slices"
	"strings"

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
}

func NewHandler(pool *pgxpool.Pool, notify *notifications.Notifier) *Handler {
	return &Handler{pool: pool, q: dbgen.New(pool), notify: notify}
}

// step is one move in a request's life: open → assigned → in_progress →
// resolved → closed.
type step struct {
	from []string
	to   string
	// assigneeMay lets the person the work is assigned to take the step;
	// otherwise only a manager can.
	assigneeMay bool
}

var steps = map[string]step{
	"assign":  {from: []string{"open", "assigned"}, to: "assigned"},
	"start":   {from: []string{"assigned"}, to: "in_progress", assigneeMay: true},
	"resolve": {from: []string{"assigned", "in_progress"}, to: "resolved", assigneeMay: true},
	"close":   {from: []string{"resolved"}, to: "closed"},
}

// Routes lets anyone report a problem.
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/maintenance", h.list)
	router.POST("/maintenance", h.create)
	for name, item := range steps {
		router.POST("/maintenance/:id/"+name, h.move(name, item))
	}
}

func (h *Handler) list(c *gin.Context) {
	var viewer pgtype.Text
	if !httpx.Is(c, httpx.Managers) {
		viewer = pgtype.Text{String: httpx.UserID(c), Valid: true}
	}
	items, err := h.q.ListMaintenance(c.Request.Context(), viewer)
	httpx.Reply(c, http.StatusOK, items, err)
}

func (h *Handler) create(c *gin.Context) {
	in, ok := httpx.Bind[struct {
		FacilityID  int64  `json:"facility_id" binding:"required,min=1"`
		Title       string `json:"title" binding:"required,max=120"`
		Description string `json:"description" binding:"required,max=2000"`
		Priority    string `json:"priority" binding:"required,oneof=low normal high critical"`
	}](c)
	if !ok {
		return
	}
	item, err := h.q.CreateMaintenance(c.Request.Context(), dbgen.CreateMaintenanceParams{
		FacilityID: in.FacilityID, ReporterID: httpx.UserID(c), Title: strings.TrimSpace(in.Title),
		Description: strings.TrimSpace(in.Description), Priority: in.Priority,
	})
	httpx.Reply(c, http.StatusCreated, item, err)
}

type moveInput struct {
	AssigneeEmail string `json:"assignee_email"`
	Resolution    string `json:"resolution" binding:"max=2000"`
}

func (h *Handler) move(name string, next step) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := httpx.ID(c, "id")
		if !ok {
			return
		}
		var in moveInput
		if c.Request.ContentLength != 0 {
			if in, ok = httpx.Bind[moveInput](c); !ok {
				return
			}
		}
		in.AssigneeEmail, in.Resolution = strings.TrimSpace(in.AssigneeEmail), strings.TrimSpace(in.Resolution)
		switch {
		case name == "assign" && in.AssigneeEmail == "":
			httpx.Fail(c, httpx.Invalid("assignee_email is required"))
			return
		case name == "resolve" && in.Resolution == "":
			httpx.Fail(c, httpx.Invalid("say how it was resolved"))
			return
		}
		h.apply(c, id, name, next, in)
	}
}

func (h *Handler) apply(c *gin.Context, id int64, name string, next step, in moveInput) {
	ctx := c.Request.Context()
	actor, manager := httpx.UserID(c), httpx.Is(c, httpx.Managers)
	var request dbgen.LockMaintenanceRow
	var assignee string
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		var err error
		if request, err = q.LockMaintenance(ctx, id); err != nil {
			return err
		}
		if !manager && !(next.assigneeMay && request.AssigneeID == actor) {
			return httpx.Forbidden("you cannot do this to the request")
		}
		if !slices.Contains(next.from, request.Status) {
			return httpx.Conflict("the request's status does not allow this")
		}
		assignee = request.AssigneeID
		if name == "assign" {
			if assignee, err = activeUser(ctx, q, in.AssigneeEmail); err != nil {
				return err
			}
		}
		resolution := ""
		if name == "resolve" {
			resolution = in.Resolution
		}
		return q.UpdateMaintenance(ctx, dbgen.UpdateMaintenanceParams{ID: id, Status: next.to, AssigneeID: assignee, Resolution: resolution})
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if name == "assign" {
		h.notify.Send(ctx, "maintenance", "Maintenance assigned to you", request.Title, assignee)
	}
	if request.ReporterID != actor {
		h.notify.Send(ctx, "maintenance", "Your maintenance request is "+strings.ReplaceAll(next.to, "_", " "), request.Title, request.ReporterID)
	}
	c.Status(http.StatusNoContent)
}

func activeUser(ctx context.Context, q *dbgen.Queries, email string) (string, error) {
	user, err := q.GetUserByEmail(ctx, email)
	if err == pgx.ErrNoRows || (err == nil && !user.IsActive) {
		return "", httpx.Invalid("no active user has that email")
	}
	if err != nil {
		return "", err
	}
	return user.ID.String(), nil
}
