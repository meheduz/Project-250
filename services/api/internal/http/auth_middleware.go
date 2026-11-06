package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"campusflow/services/api/internal/auth"
	"github.com/gin-gonic/gin"
)

// Context keys set by Authenticate.
const (
	ContextUserID = "user_id"
	ContextRole   = "role"
	ContextToken  = "token"
)

type TokenValidator interface {
	ValidateToken(ctx context.Context, value string) (auth.Claims, error)
}

// Authenticate requires a valid "Authorization: Bearer <token>" header and
// stores the caller's user ID and role on the request.
func Authenticate(validator TokenValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		value, found := strings.CutPrefix(header, "Bearer ")
		if !found || strings.TrimSpace(value) == "" {
			JSONError(c, http.StatusUnauthorized, "authentication required")
			return
		}
		claims, err := validator.ValidateToken(c.Request.Context(), strings.TrimSpace(value))
		switch {
		case err == nil:
		case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrInactive), errors.Is(err, auth.ErrTokenExpired):
			JSONError(c, http.StatusUnauthorized, "invalid or expired token")
			return
		default:
			// A failed account lookup must not look like a signed-out user.
			log.Printf("authenticate: %v", err)
			JSONError(c, http.StatusInternalServerError, "internal error")
			return
		}
		c.Set(ContextUserID, claims.UserID)
		c.Set(ContextRole, claims.Role)
		c.Set(ContextToken, strings.TrimSpace(value))
		c.Next()
	}
}

// RequireRole allows the request only if Authenticate set one of roles.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(c *gin.Context) {
		if !allowed[c.GetString(ContextRole)] {
			JSONError(c, http.StatusForbidden, "insufficient permissions")
			return
		}
		c.Next()
	}
}
