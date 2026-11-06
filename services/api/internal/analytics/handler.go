// Package analytics serves usage reports computed from stored records.
package analytics

import (
	"net/http"
	"strconv"
	"time"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxWindow = 366 * 24 * time.Hour

type Handler struct{ q *dbgen.Queries }

func NewHandler(db dbgen.DBTX) *Handler { return &Handler{q: dbgen.New(db)} }

// Routes expects router to require a role that may see reports.
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/reports/rooms", h.rooms)
	router.GET("/reports/workload", h.workload)
	router.GET("/reports/equipment", h.equipment)
	router.GET("/reports/maintenance", httpx.List(h.q.MaintenanceReport))
}

// rooms reports booked hours between from and to (dates, to inclusive).
// Utilization compares them with hours_per_day for every day in the window.
func (h *Handler) rooms(c *gin.Context) {
	from, errFrom := time.Parse(time.DateOnly, c.Query("from"))
	to, errTo := time.Parse(time.DateOnly, c.Query("to"))
	hours, errHours := strconv.ParseFloat(c.Query("hours_per_day"), 64)
	until := to.AddDate(0, 0, 1)
	if errFrom != nil || errTo != nil || errHours != nil || !(hours > 0 && hours <= 24) || to.Before(from) || until.Sub(from) > maxWindow {
		httpx.Fail(c, httpx.Invalid("give from and to as dates at most a year apart, and hours_per_day from 1 to 24"))
		return
	}
	rows, err := h.q.RoomUsageReport(c.Request.Context(), dbgen.RoomUsageReportParams{
		Since: pgtype.Timestamptz{Time: from, Valid: true}, Until: pgtype.Timestamptz{Time: until, Valid: true},
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	available := until.Sub(from).Hours() / 24 * hours
	type usage struct {
		dbgen.RoomUsageReportRow
		Utilization float64 `json:"utilization"`
	}
	result := make([]usage, len(rows))
	for i, row := range rows {
		result[i] = usage{row, row.BookedHours / available * 100}
	}
	httpx.Reply(c, http.StatusOK, result, nil)
}

func (h *Handler) workload(c *gin.Context) {
	term, err := strconv.ParseInt(c.Query("term_id"), 10, 64)
	if err != nil || term <= 0 {
		httpx.Fail(c, httpx.Invalid("term_id is required"))
		return
	}
	items, err := h.q.WorkloadReport(c.Request.Context(), term)
	httpx.Reply(c, http.StatusOK, items, err)
}

func (h *Handler) equipment(c *gin.Context) {
	states, err := h.q.EquipmentReport(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	overdue, err := h.q.OverdueLoans(c.Request.Context())
	httpx.Reply(c, http.StatusOK, gin.H{"states": states, "overdue_loans": overdue}, err)
}
