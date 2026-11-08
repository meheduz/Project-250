package sso

import (
	"context"
	"errors"
	"log"
	"net/http"

	"campusflow/services/api/internal/auth"
	"github.com/gin-gonic/gin"
)

// Accounts finds who a verified email belongs to and starts their session.
type Accounts interface {
	IdentityByEmail(ctx context.Context, email string) (auth.Identity, error)
}

type Sessions interface {
	IssueFor(identity auth.Identity) (auth.Token, error)
}

type Handler struct {
	provider *Provider
	accounts Accounts
	sessions Sessions
}

func NewHandler(provider *Provider, accounts Accounts, sessions Sessions) *Handler {
	return &Handler{provider: provider, accounts: accounts, sessions: sessions}
}

// Routes registers the public sign-in endpoints. guards run before the ones
// that do work, such as the login rate limit.
func (h *Handler) Routes(public *gin.RouterGroup, guards ...gin.HandlerFunc) {
	public.GET("/auth/oidc", h.status)
	public.POST("/auth/oidc/start", append(guards, h.start)...)
	public.POST("/auth/oidc/callback", append(guards, h.callback)...)
}

func (h *Handler) status(c *gin.Context) {
	config := h.provider.Config()
	label := config.Label
	if label == "" {
		label = "Sign in with your university account"
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"enabled": config.Enabled(), "label": label}})
}

func (h *Handler) start(c *gin.Context) {
	if !h.provider.Config().Enabled() {
		c.JSON(http.StatusNotFound, gin.H{"error": "single sign-on is not set up"})
		return
	}
	start, err := h.provider.Begin(c.Request.Context())
	if err != nil {
		log.Printf("sso start: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "the identity provider is unavailable; try again shortly"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": start})
}

func (h *Handler) callback(c *gin.Context) {
	if !h.provider.Config().Enabled() {
		c.JSON(http.StatusNotFound, gin.H{"error": "single sign-on is not set up"})
		return
	}
	var in struct {
		Code     string `json:"code"`
		Verifier string `json:"verifier"`
		Nonce    string `json:"nonce"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	email, err := h.provider.Finish(c.Request.Context(), in.Code, in.Verifier, in.Nonce)
	switch {
	case errors.Is(err, ErrNotAllowed), errors.Is(err, ErrUnverified), errors.Is(err, ErrNoEmail), errors.Is(err, ErrState):
		log.Printf("sso callback rejected: %v", err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": publicMessage(err)})
		return
	case err != nil:
		log.Printf("sso callback: %v", err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "sign-in with your identity provider failed; try again"})
		return
	}
	identity, err := h.accounts.IdentityByEmail(c.Request.Context(), email)
	if errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrInactive) {
		// Same message for both, so this cannot be used to find accounts.
		c.JSON(http.StatusForbidden, gin.H{"error": "there is no active CampusFlow account for " + email + "; ask an administrator"})
		return
	}
	if err != nil {
		log.Printf("sso callback: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	token, err := h.sessions.IssueFor(identity)
	if err != nil {
		log.Printf("sso callback: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	// Lets the audit log say who signed in.
	c.Set("user_id", token.UserID)
	c.JSON(http.StatusOK, gin.H{"data": token})
}

func publicMessage(err error) string {
	for _, known := range []error{ErrNotAllowed, ErrUnverified, ErrNoEmail, ErrState} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "sign-in failed"
}
