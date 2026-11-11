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
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxWindow = 366 * 24 * time.Hour

type Handler struct {
	q    *dbgen.Queries
	pool *pgxpool.Pool
}

func NewHandler(db dbgen.DBTX) *Handler {
	handler := &Handler{q: dbgen.New(db)}
	if pool, ok := db.(*pgxpool.Pool); ok {
		handler.pool = pool
	}
	return handler
}

// Routes expects router to require a role that may see reports.
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/reports/rooms", h.rooms)
	router.GET("/reports/workload", h.workload)
	router.GET("/reports/equipment", h.equipment)
	router.GET("/reports/maintenance", httpx.List(h.q.MaintenanceReport))
	router.GET("/reports/scheduling", h.scheduling)
}

func (h *Handler) scheduling(c *gin.Context) {
	if h.pool == nil {
		httpx.Fail(c, httpx.Error{Status: http.StatusServiceUnavailable, Message: "scheduling reports need PostgreSQL"})
		return
	}
	rows, err := h.pool.Query(c.Request.Context(), `
		SELECT term_id, COUNT(*)::int,
		       COUNT(*) FILTER (WHERE status = 'published')::int,
		       COALESCE(AVG(score), 0)::float8,
		       COALESCE(MIN(score), 0)::int,
		       COALESCE(MAX(score), 0)::int,
		       COALESCE(SUM(jsonb_array_length(sessions)), 0)::int
		FROM timetables GROUP BY term_id ORDER BY term_id DESC`)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer rows.Close()
	type item struct {
		TermID            int64   `json:"term_id"`
		Timetables        int     `json:"timetables"`
		Published         int     `json:"published"`
		AverageScore      float64 `json:"average_score"`
		BestScore         int     `json:"best_score"`
		WorstScore        int     `json:"worst_score"`
		ScheduledSessions int     `json:"scheduled_sessions"`
	}
	result := []item{}
	for rows.Next() {
		var value item
		if err := rows.Scan(&value.TermID, &value.Timetables, &value.Published, &value.AverageScore, &value.BestScore, &value.WorstScore, &value.ScheduledSessions); err != nil {
			httpx.Fail(c, err)
			return
		}
		result = append(result, value)
	}
	httpx.Reply(c, http.StatusOK, result, rows.Err())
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
