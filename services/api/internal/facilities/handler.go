package facilities

import (
	"context"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"time"
)

type Handler struct {
	service *Service
	// OnCancel, if set, hears of a booking cancelled by someone other than
	// its owner.
	OnCancel func(context.Context, Reservation)
	// OnDecision, if set, hears that a pending booking was approved or
	// rejected; reason is the manager's note on a rejection.
	OnDecision func(ctx context.Context, item Reservation, approved bool, reason string)
}

// needsApproval reports whether bookings made by role wait for a manager.
// Students' requests do; staff book directly.
func needsApproval(role string) bool { return role == "student" }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// ManagerRoles may create facilities and cancel any reservation.
var ManagerRoles = []string{"super_admin", "department_admin", "facility_manager"}

func isManager(role string) bool {
	for _, item := range ManagerRoles {
		if item == role {
			return true
		}
	}
	return false
}

// Routes expects router to run the authentication middleware. requireManager
// guards creating and changing facilities.
func (h *Handler) Routes(router *gin.RouterGroup, requireManager gin.HandlerFunc) {
	router.GET("/facilities", h.list)
	router.POST("/facilities", requireManager, h.create)
	router.GET("/facilities/:id", h.get)
	router.PATCH("/facilities/:id", requireManager, h.update)
	router.GET("/facilities/:id/reservations", h.reservations)
	router.POST("/facilities/:id/reservations", h.reserve)
	router.DELETE("/reservations/:id", h.cancel)
	router.GET("/me/reservations", h.mine)
	router.GET("/reservations/pending", requireManager, h.pending)
	router.POST("/reservations/:id/approve", requireManager, h.approve)
	router.POST("/reservations/:id/reject", requireManager, h.reject)
}

func (h *Handler) mine(c *gin.Context) {
	items, err := h.service.Mine(c, c.GetString("user_id"))
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *Handler) pending(c *gin.Context) {
	items, err := h.service.Pending(c)
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *Handler) approve(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	item, err := h.service.Approve(c, id, c.GetString("user_id"))
	if err != nil {
		facilityError(c, err)
		return
	}
	if h.OnDecision != nil {
		h.OnDecision(c.Request.Context(), item, true, "")
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *Handler) reject(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(400, gin.H{"error": "invalid body"})
			return
		}
	}
	if len(body.Reason) > 500 {
		c.JSON(400, gin.H{"error": "reason is too long"})
		return
	}
	item, err := h.service.Reject(c, id)
	if err != nil {
		facilityError(c, err)
		return
	}
	if h.OnDecision != nil {
		h.OnDecision(c.Request.Context(), item, false, body.Reason)
	}
	c.Status(http.StatusNoContent)
}
func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	return id, err == nil && id > 0
}
func (h *Handler) list(c *gin.Context) {
	items, err := h.service.List(c)
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}
func (h *Handler) create(c *gin.Context) {
	var input Input
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	item, err := h.service.Create(c, input)
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}
func (h *Handler) get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	item, err := h.service.Get(c, id)
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(200, gin.H{"data": item})
}

func (h *Handler) update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		Input
		Active *bool `json:"is_active" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	item, err := h.service.Edit(c, id, body.Input, *body.Active)
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// maxReservationWindow bounds how far apart from and to may be.
const maxReservationWindow = 366 * 24 * time.Hour

// reservations lists a facility's bookings that overlap [from, to). Both are
// RFC 3339 times; they default to now and 30 days later.
func (h *Handler) reservations(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	from, to := time.Now(), time.Time{}
	if value := c.Query("from"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			c.JSON(400, gin.H{"error": "from must be an RFC 3339 time"})
			return
		}
		from = parsed
	}
	to = from.Add(30 * 24 * time.Hour)
	if value := c.Query("to"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			c.JSON(400, gin.H{"error": "to must be an RFC 3339 time"})
			return
		}
		to = parsed
	}
	if !to.After(from) || to.Sub(from) > maxReservationWindow {
		c.JSON(400, gin.H{"error": "to must be after from and at most 366 days later"})
		return
	}
	if _, err := h.service.Get(c, id); err != nil {
		facilityError(c, err)
		return
	}
	items, err := h.service.Reservations(c, id, from, to)
	if err != nil {
		facilityError(c, err)
		return
	}
	if items == nil {
		items = []Reservation{}
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *Handler) reserve(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		StartsAt time.Time `json:"starts_at"`
		EndsAt   time.Time `json:"ends_at"`
		Purpose  string    `json:"purpose"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	item, err := h.service.Reserve(c, id, c.GetString("user_id"), body.StartsAt, body.EndsAt, body.Purpose, needsApproval(c.GetString("role")))
	if err != nil {
		facilityError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}
func (h *Handler) cancel(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	item, err := h.service.CancelReservationBy(c, id, c.GetString("user_id"), isManager(c.GetString("role")))
	if err != nil {
		facilityError(c, err)
		return
	}
	if h.OnCancel != nil && item.ReservedBy != c.GetString("user_id") {
		h.OnCancel(c.Request.Context(), item)
	}
	c.Status(http.StatusNoContent)
}
func facilityError(c *gin.Context, err error) {
	status := 500
	message := "internal error"
	switch err {
	case ErrNotFound:
		status = 404
	case ErrDuplicate, ErrConflict, ErrExamBooking, ErrDecided, ErrClassClash:
		status = 409
	case ErrInvalid, ErrPast:
		status = 400
	case ErrForbidden:
		status = 403
	}
	if status != 500 {
		message = err.Error()
	}
	c.JSON(status, gin.H{"error": message})
}
