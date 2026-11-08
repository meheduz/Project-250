package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// Routes registers login on public and logout/me on authenticated, which must
// already run the authentication middleware.
// guards run before login, such as a per-client rate limit.
func (h *Handler) Routes(public, authenticated *gin.RouterGroup, guards ...gin.HandlerFunc) {
	public.POST("/auth/login", append(guards, h.login)...)
	authenticated.POST("/auth/logout", h.logout)
	authenticated.GET("/auth/me", h.me)
}

func (h *Handler) login(c *gin.Context) {
	var input LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	token, err := h.service.Login(c.Request.Context(), input)
	switch {
	case err == nil:
		// Lets the audit log say who signed in.
		c.Set("user_id", token.UserID)
		c.JSON(http.StatusOK, gin.H{"data": token})
	case errors.Is(err, ErrLocked):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many failed attempts, try again later"})
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInactive):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "login failed"})
	}
}

func (h *Handler) logout(c *gin.Context) {
	if err := h.service.Logout(c.Request.Context(), c.GetString("token")); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user_id": c.GetString("user_id"), "role": c.GetString("role")}})
}
