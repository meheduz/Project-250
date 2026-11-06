package users

import (
	"errors"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
	"strconv"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/users", h.list)
	router.POST("/users", h.create)
	router.GET("/users/:id", h.get)
	router.PATCH("/users/:id", h.update)
	router.POST("/users/:id/deactivate", h.deactivate)
	router.POST("/users/:id/password", h.resetPassword)
}

// SelfRoutes serves what any signed-in user may do to their own account.
func (h *Handler) SelfRoutes(router *gin.RouterGroup) {
	router.POST("/auth/password", h.changePassword)
}

func (h *Handler) changePassword(c *gin.Context) {
	var body struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), c.GetString("user_id"), body.Current, body.New); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) resetPassword(c *gin.Context) {
	var body struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if err := h.service.ResetPassword(c.Request.Context(), actorRole(c), userID(c), body.Password); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func actorRole(c *gin.Context) Role {
	return Role(c.GetString("role"))
}
func userID(c *gin.Context) string { return c.Param("id") }

func (h *Handler) list(c *gin.Context) {
	filter := Filter{Query: c.Query("q"), Role: Role(c.Query("role"))}
	filter.DepartmentID, _ = strconv.ParseInt(c.Query("department_id"), 10, 64)
	filter.Limit, _ = strconv.Atoi(c.Query("limit"))
	filter.Offset, _ = strconv.Atoi(c.Query("offset"))
	users, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": users, "limit": filter.Normalize().Limit, "offset": filter.Normalize().Offset})
}

func (h *Handler) create(c *gin.Context) {
	var body struct {
		CreateInput
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	user, err := h.service.Create(c.Request.Context(), actorRole(c), body.CreateInput, body.Password)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": user})
}

func (h *Handler) get(c *gin.Context) {
	user, err := h.service.Get(c.Request.Context(), userID(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": user})
}

func (h *Handler) update(c *gin.Context) {
	var input UpdateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	user, err := h.service.Update(c.Request.Context(), actorRole(c), userID(c), input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": user})
}

func (h *Handler) deactivate(c *gin.Context) {
	user, err := h.service.Deactivate(c.Request.Context(), actorRole(c), userID(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": user})
}

func writeServiceError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, ErrInvalidUser), errors.Is(err, ErrEmailRequired), errors.Is(err, ErrEmailInvalid),
		errors.Is(err, ErrNameRequired), errors.Is(err, ErrRoleRequired), errors.Is(err, ErrPasswordTooShort),
		errors.Is(err, ErrPasswordTooLong), errors.Is(err, ErrUnknownDepartment), errors.Is(err, ErrWrongPassword):
		status = http.StatusBadRequest
	}
	message := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("users: %v", err)
		message = "internal error"
	}
	c.JSON(status, gin.H{"error": message})
}
