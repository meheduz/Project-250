package facilities

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"time"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/facilities", h.list)
	router.POST("/facilities", h.create)
	router.GET("/facilities/:id", h.get)
	router.POST("/facilities/:id/reservations", h.reserve)
	router.DELETE("/reservations/:id", h.cancel)
}
func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	return id, err == nil && id > 0
}
func (h *Handler) list(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"data": h.service.List(c)}) }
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
func (h *Handler) reserve(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		User     string    `json:"user"`
		StartsAt time.Time `json:"starts_at"`
		EndsAt   time.Time `json:"ends_at"`
		Purpose  string    `json:"purpose"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	item, err := h.service.Reserve(c, id, body.User, body.StartsAt, body.EndsAt, body.Purpose)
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
	if err := h.service.CancelReservation(c, id); err != nil {
		facilityError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func facilityError(c *gin.Context, err error) {
	status := 500
	switch err {
	case ErrNotFound:
		status = 404
	case ErrDuplicate, ErrConflict:
		status = 409
	case ErrInvalid:
		status = 400
	}
	c.JSON(status, gin.H{"error": err.Error()})
}
