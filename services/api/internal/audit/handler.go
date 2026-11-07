// Package audit records who changed what.
package audit

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct{ q *dbgen.Queries }

func NewHandler(db dbgen.DBTX) *Handler { return &Handler{q: dbgen.New(db)} }

// Record is middleware that logs every request that changed something. Request
// bodies are never stored. A logging failure does not undo the change.
func (h *Handler) Record() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		method, status := c.Request.Method, c.Writer.Status()
		if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || status >= 400 || c.FullPath() == "" {
			return
		}
		err := h.q.RecordAudit(context.WithoutCancel(c.Request.Context()), dbgen.RecordAuditParams{
			ActorID: httpx.UserID(c), Method: method, Route: c.FullPath(), Path: c.Request.URL.Path, Status: int32(status),
		})
		if err != nil {
			log.Printf("audit %s %s: %v", method, c.Request.URL.Path, err)
		}
	}
}

// Routes expects the caller to guard it: the log covers everyone.
func (h *Handler) Routes(router gin.IRoutes) {
	router.GET("/audit", h.list)
}

func (h *Handler) list(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset = min(max(offset, 0), 1_000_000)
	items, err := h.q.ListAudit(c.Request.Context(), dbgen.ListAuditParams{
		Query: pgtype.Text{String: c.Query("q"), Valid: c.Query("q") != ""}, RowLimit: int32(limit), RowOffset: int32(offset),
	})
	httpx.Reply(c, http.StatusOK, items, err)
}
