package sso

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"campusflow/services/api/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
)

// fakeProvider is a minimal OpenID Connect provider: discovery, signing keys,
// and a token endpoint that enforces PKCE and returns ID tokens with the
// claims a test sets.
type fakeProvider struct {
	t      *testing.T
	server *httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	// codes maps an issued authorization code to its PKCE challenge and nonce.
	codes  map[string][2]string
	claims map[string]any
}

func newFakeProvider(t *testing.T) *fakeProvider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{t: t, key: key, codes: map[string][2]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                p.server.URL,
			"authorization_endpoint":                p.server.URL + "/authorize",
			"token_endpoint":                        p.server.URL + "/token",
			"jwks_uri":                              p.server.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		p.mu.Lock()
		issued, ok := p.codes[r.PostForm.Get("code")]
		delete(p.codes, r.PostForm.Get("code"))
		claims := p.claims
		p.mu.Unlock()
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != issued[0] {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		full := map[string]any{"iss": p.server.URL, "aud": "campusflow", "sub": "u1", "nonce": issued[1],
			"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix()}
		for k, v := range claims {
			full[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": p.sign(full)})
	})
	p.server = httptest.NewServer(mux)
	t.Cleanup(p.server.Close)
	return p
}

func (p *fakeProvider) sign(claims map[string]any) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		p.t.Fatal(err)
	}
	payload, _ := json.Marshal(claims)
	object, err := signer.Sign(payload)
	if err != nil {
		p.t.Fatal(err)
	}
	compact, _ := object.CompactSerialize()
	return compact
}

// authorize plays the browser and the provider's login page: it takes the
// authorization URL and returns the code the provider would redirect with.
func (p *fakeProvider) authorize(t *testing.T, start Start) string {
	t.Helper()
	parsed, err := url.Parse(start.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	if q.Get("state") != start.State || q.Get("code_challenge_method") != "S256" || q.Get("nonce") != start.Nonce || !strings.Contains(q.Get("scope"), "openid") {
		t.Fatalf("authorization URL is missing state, PKCE or nonce: %s", start.URL)
	}
	code := "code-" + start.State[:8]
	p.mu.Lock()
	p.codes[code] = [2]string{q.Get("code_challenge"), q.Get("nonce")}
	p.mu.Unlock()
	return code
}

func (p *fakeProvider) setClaims(claims map[string]any) {
	p.mu.Lock()
	p.claims = claims
	p.mu.Unlock()
}

func config(p *fakeProvider) Config {
	return Config{Issuer: p.server.URL, ClientID: "campusflow", ClientSecret: "s", RedirectURL: "https://campus.example/api/sso/callback", RequireVerifiedEmail: true}
}

func TestSignInFlow(t *testing.T) {
	fake := newFakeProvider(t)
	ctx := context.Background()
	cases := []struct {
		name    string
		config  func(Config) Config
		claims  map[string]any
		tamper  func(*Start)
		want    string
		wantErr error
	}{
		{name: "verified email", claims: map[string]any{"email": "Rahman@Uni.EDU", "email_verified": true}, want: "rahman@uni.edu"},
		{name: "unverified email", claims: map[string]any{"email": "a@uni.edu", "email_verified": false}, wantErr: ErrUnverified},
		{name: "claim missing", claims: map[string]any{"email": "a@uni.edu"}, wantErr: ErrUnverified},
		{name: "no email", claims: map[string]any{}, wantErr: ErrNoEmail},
		{name: "domain not allowed", config: func(c Config) Config { c.AllowedDomains = []string{"uni.edu"}; return c },
			claims: map[string]any{"email": "a@gmail.com", "email_verified": true}, wantErr: ErrNotAllowed},
		{name: "Entra style username", config: func(c Config) Config { c.RequireVerifiedEmail = false; return c },
			claims: map[string]any{"preferred_username": "b@uni.edu"}, want: "b@uni.edu"},
		{name: "wrong PKCE verifier", claims: map[string]any{"email": "a@uni.edu", "email_verified": true},
			tamper: func(s *Start) { s.Verifier = strings.Repeat("x", 43) }, wantErr: ErrState},
		{name: "replayed nonce", claims: map[string]any{"email": "a@uni.edu", "email_verified": true},
			tamper: func(s *Start) { s.Nonce = "another" }, wantErr: ErrState},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config(fake)
			if tc.config != nil {
				cfg = tc.config(cfg)
			}
			provider := New(cfg)
			start, err := provider.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			code := fake.authorize(t, start)
			fake.setClaims(tc.claims)
			if tc.tamper != nil {
				tc.tamper(&start)
			}
			email, err := provider.Finish(ctx, code, start.Verifier, start.Nonce)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %q %v", tc.wantErr, email, err)
				}
				return
			}
			if err != nil || email != tc.want {
				t.Fatalf("expected %q, got %q %v", tc.want, email, err)
			}
		})
	}
}

func TestForgedTokenIsRejected(t *testing.T) {
	fake := newFakeProvider(t)
	provider := New(config(fake))
	start, _ := provider.Begin(context.Background())
	code := fake.authorize(t, start)
	// Same claims, but signed by a key the provider never published.
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	fake.key, other = other, fake.key
	fake.setClaims(map[string]any{"email": "a@uni.edu", "email_verified": true})
	if _, err := provider.Finish(context.Background(), code, start.Verifier, start.Nonce); err == nil {
		t.Fatal("a token signed with an unpublished key was accepted")
	}
	fake.key = other
}

type fakeAccounts map[string]auth.Identity

func (a fakeAccounts) IdentityByEmail(_ context.Context, email string) (auth.Identity, error) {
	if identity, ok := a[email]; ok {
		return identity, nil
	}
	return auth.Identity{}, auth.ErrInvalidCredentials
}

type fakeSessions struct{}

func (fakeSessions) IssueFor(identity auth.Identity) (auth.Token, error) {
	return auth.Token{Value: "session-for-" + identity.UserID, UserID: identity.UserID, Role: identity.Role}, nil
}

func TestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := newFakeProvider(t)
	provider := New(config(fake))
	router := gin.New()
	NewHandler(provider, fakeAccounts{"rahman@uni.edu": {UserID: "u-7", Role: "faculty"}}, fakeSessions{}).Routes(router.Group("/api/v1"))
	call := func(method, path, body string) (int, map[string]any) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		decoded := map[string]any{}
		_ = json.Unmarshal(response.Body.Bytes(), &decoded)
		return response.Code, decoded
	}
	if _, body := call(http.MethodGet, "/api/v1/auth/oidc", ""); body["data"].(map[string]any)["enabled"] != true {
		t.Fatalf("status: %v", body)
	}
	signIn := func(email string) (int, map[string]any) {
		_, started := call(http.MethodPost, "/api/v1/auth/oidc/start", "")
		var start Start
		raw, _ := json.Marshal(started["data"])
		_ = json.Unmarshal(raw, &start)
		code := fake.authorize(t, start)
		fake.setClaims(map[string]any{"email": email, "email_verified": true})
		body, _ := json.Marshal(map[string]string{"code": code, "verifier": start.Verifier, "nonce": start.Nonce})
		return call(http.MethodPost, "/api/v1/auth/oidc/callback", string(body))
	}
	if code, body := signIn("rahman@uni.edu"); code != http.StatusOK || body["data"].(map[string]any)["token"] != "session-for-u-7" {
		t.Fatalf("known account: %d %v", code, body)
	}
	if code, body := signIn("stranger@uni.edu"); code != http.StatusForbidden || !strings.Contains(body["error"].(string), "no active CampusFlow account") {
		t.Fatalf("unknown account: %d %v", code, body)
	}

	disabled := gin.New()
	NewHandler(New(Config{}), fakeAccounts{}, fakeSessions{}).Routes(disabled.Group("/api/v1"))
	response := httptest.NewRecorder()
	disabled.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/auth/oidc/start", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("start without configuration: expected 404, got %d", response.Code)
	}
}
