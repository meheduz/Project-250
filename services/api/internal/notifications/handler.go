// Package notifications stores messages for users and serves their inbox.
package notifications

import (
	"context"
	"log"
	"net/http"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
)

// Notifier sends messages about things that already happened.
type Notifier struct{ q *dbgen.Queries }

func NewNotifier(db dbgen.DBTX) *Notifier { return &Notifier{q: dbgen.New(db)} }

// Send notifies the active users among userIDs. A failure is logged, not
// returned: the action being reported has already succeeded. A nil Notifier
// sends nothing.
func (n *Notifier) Send(ctx context.Context, kind, title, message string, userIDs ...string) {
	if n == nil || len(userIDs) == 0 {
		return
	}
	// The change is committed, so notify even if the caller has gone.
	ctx = context.WithoutCancel(ctx)
	if err := n.q.Notify(ctx, dbgen.NotifyParams{Kind: kind, Title: title, Message: message, UserIds: userIDs}); err != nil {
		log.Printf("notify %s: %v", kind, err)
	}
}

type Handler struct{ q *dbgen.Queries }

func NewHandler(db dbgen.DBTX) *Handler { return &Handler{q: dbgen.New(db)} }

// Routes serves each user their own messages; admin guards announcements.
func (h *Handler) Routes(router *gin.RouterGroup, admin gin.HandlerFunc) {
	router.GET("/notifications", h.list)
	router.GET("/notifications/unread-count", h.unread)
	router.POST("/notifications/read-all", h.readAll)
	router.POST("/notifications/:id/read", h.read)
	router.DELETE("/notifications/:id", h.remove)
	router.POST("/announcements", admin, h.announce)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.q.ListNotifications(c.Request.Context(), httpx.UserID(c))
	httpx.Reply(c, http.StatusOK, items, err)
}

func (h *Handler) unread(c *gin.Context) {
	count, err := h.q.UnreadCount(c.Request.Context(), httpx.UserID(c))
	httpx.Reply(c, http.StatusOK, gin.H{"unread": count}, err)
}

func (h *Handler) readAll(c *gin.Context) {
	httpx.Done(c, 1, h.q.MarkAllRead(c.Request.Context(), httpx.UserID(c)))
}

func (h *Handler) read(c *gin.Context) {
	if id, ok := httpx.ID(c, "id"); ok {
		rows, err := h.q.MarkRead(c.Request.Context(), dbgen.MarkReadParams{ID: id, UserID: httpx.UserID(c)})
		httpx.Done(c, rows, err)
	}
}

func (h *Handler) remove(c *gin.Context) {
	if id, ok := httpx.ID(c, "id"); ok {
		rows, err := h.q.DeleteNotification(c.Request.Context(), dbgen.DeleteNotificationParams{ID: id, UserID: httpx.UserID(c)})
		httpx.Done(c, rows, err)
	}
}

func (h *Handler) announce(c *gin.Context) {
	in, ok := httpx.Bind[struct {
		Title   string `json:"title" binding:"required,max=120"`
		Message string `json:"message" binding:"required,max=2000"`
		Role    string `json:"role" binding:"omitempty,oneof=super_admin department_admin hod faculty student facility_manager"`
	}](c)
	if !ok {
		return
	}
	sent, err := h.q.Announce(c.Request.Context(), dbgen.AnnounceParams{Title: in.Title, Message: in.Message, Role: in.Role})
	httpx.Reply(c, http.StatusCreated, gin.H{"recipients": sent}, err)
}
