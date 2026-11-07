// Package sso signs people in through the university's identity provider
// with OpenID Connect (authorization code flow with PKCE): Microsoft Entra ID,
// Google Workspace, Okta, Keycloak, or Shibboleth with an OIDC front end.
//
// It only signs in accounts that already exist, matched by verified email.
// Accounts are created by an administrator or the people import, because the
// identity provider does not know what someone may do in CampusFlow.
package sso

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Config comes from CAMPUSFLOW_OIDC_* settings.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the web app's callback, https://<host>/api/sso/callback.
	RedirectURL string
	// Label is the button text, such as "Sign in with your university account".
	Label string
	// AllowedDomains limits sign-in to these email domains (empty allows any
	// domain the provider vouches for).
	AllowedDomains []string
	// RequireVerifiedEmail rejects tokens whose email_verified claim is not
	// true. Some providers (notably Entra ID) omit the claim; set false only
	// for a provider that controls every address in its directory.
	RequireVerifiedEmail bool
}

// Enabled reports whether single sign-on is configured.
func (c Config) Enabled() bool { return c.Issuer != "" && c.ClientID != "" }

// Errors from Finish. ErrNotAllowed and ErrUnverified are shown to people.
var (
	ErrNotAllowed = errors.New("this email domain cannot sign in here")
	ErrUnverified = errors.New("your identity provider has not verified this email address")
	ErrNoEmail    = errors.New("your identity provider did not share an email address")
	ErrState      = errors.New("the sign-in attempt expired or was tampered with; start again")
)

// Start is what the web app needs to send the browser to the provider. It
// keeps State, Nonce and Verifier in a short-lived httpOnly cookie and gives
// them back to Finish.
type Start struct {
	URL      string `json:"url"`
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

// Provider talks to the identity provider. Discovery happens on first use,
// so the API starts even when the provider is briefly unreachable.
type Provider struct {
	config Config
	mu     sync.Mutex
	ready  *ready
	// retryAfter rate-limits discovery attempts after a failure.
	retryAfter time.Time
}

type ready struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func New(config Config) *Provider { return &Provider{config: config} }

func (p *Provider) Config() Config { return p.config }

func (p *Provider) load(ctx context.Context) (*ready, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready != nil {
		return p.ready, nil
	}
	if time.Now().Before(p.retryAfter) {
		return nil, errors.New("identity provider unavailable; try again shortly")
	}
	discoverCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(discoverCtx, p.config.Issuer)
	if err != nil {
		p.retryAfter = time.Now().Add(30 * time.Second)
		return nil, fmt.Errorf("discover identity provider %s: %w", p.config.Issuer, err)
	}
	p.ready = &ready{
		oauth: oauth2.Config{
			ClientID:     p.config.ClientID,
			ClientSecret: p.config.ClientSecret,
			RedirectURL:  p.config.RedirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		// Checks signature (keys fetched and rotated from the provider's
		// JWKS), issuer, audience (our client ID) and expiry.
		verifier: provider.Verifier(&oidc.Config{ClientID: p.config.ClientID}),
	}
	return p.ready, nil
}

// Begin creates a new sign-in attempt.
func (p *Provider) Begin(ctx context.Context) (Start, error) {
	r, err := p.load(ctx)
	if err != nil {
		return Start{}, err
	}
	state, err := random()
	if err != nil {
		return Start{}, err
	}
	nonce, err := random()
	if err != nil {
		return Start{}, err
	}
	verifier := oauth2.GenerateVerifier()
	url := r.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	return Start{URL: url, State: state, Nonce: nonce, Verifier: verifier}, nil
}

// Finish exchanges the authorization code and returns the verified email.
// The web app has already checked that the state matches its cookie.
func (p *Provider) Finish(ctx context.Context, code, verifier, nonce string) (string, error) {
	if code == "" || verifier == "" || nonce == "" {
		return "", ErrState
	}
	r, err := p.load(ctx)
	if err != nil {
		return "", err
	}
	exchangeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := r.oauth.Exchange(exchangeCtx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrState, err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return "", errors.New("the identity provider returned no ID token")
	}
	idToken, err := r.verifier.Verify(exchangeCtx, raw)
	if err != nil {
		return "", fmt.Errorf("invalid ID token: %w", err)
	}
	if idToken.Nonce != nonce {
		return "", ErrState
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified *bool  `json:"email_verified"`
		// Entra ID puts the sign-in name here when email is not released.
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return "", err
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" && !p.config.RequireVerifiedEmail && strings.Contains(claims.PreferredUsername, "@") {
		email = strings.ToLower(strings.TrimSpace(claims.PreferredUsername))
	}
	if email == "" {
		return "", ErrNoEmail
	}
	if p.config.RequireVerifiedEmail && (claims.EmailVerified == nil || !*claims.EmailVerified) {
		return "", ErrUnverified
	}
	if len(p.config.AllowedDomains) > 0 {
		_, domain, _ := strings.Cut(email, "@")
		if !slices.Contains(p.config.AllowedDomains, domain) {
			return "", ErrNotAllowed
		}
	}
	return email, nil
}

func random() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
