package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"campusflow/services/api/internal/auth"
	"campusflow/services/api/internal/sso"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	// MigrationsDir holds the NNN_name.sql files applied at startup.
	MigrationsDir string
	SessionTTL    time.Duration
	// JWTSecret signs login tokens. Required, at least 32 bytes.
	JWTSecret []byte
	// Bootstrap creates the first super admin on startup when Email is set.
	Bootstrap BootstrapAdmin
	// SkipMigrations stops the API applying migrations at startup. Production
	// sets it and runs "campusflow-api migrate" as a separate step, so the
	// long-running API does not need rights to change the schema.
	SkipMigrations bool
	// TrustedProxies lists the addresses (IPs or CIDRs) allowed to set
	// X-Forwarded-For, such as the web app's network. Empty trusts none.
	TrustedProxies []string
	// ProxySecret (CAMPUSFLOW_PROXY_SECRET), when set, is a shared secret
	// the web app sends with every request. The API then refuses requests
	// without it (except health checks) and takes the client address from
	// the web app's X-CampusFlow-Client-IP header. Use it when the API is
	// reachable from the internet, as on Render behind a Vercel-hosted web
	// app, where no fixed proxy address can be trusted.
	ProxySecret string
	// MigratorDatabaseURL (CAMPUSFLOW_MIGRATOR_DATABASE_URL) is used by
	// "campusflow-api migrate" instead of DatabaseURL when set, so one
	// service can run migrations as the schema owner before it starts as the
	// least-privilege API role.
	MigratorDatabaseURL string
	// RunWorker (CAMPUSFLOW_RUN_WORKER=true) runs the timetable worker inside
	// the API process, for hosts with a single free service (Render free).
	RunWorker bool
	// WorkerJobTimeout (CAMPUSFLOW_WORKER_JOB_TIMEOUT) limits one solver job
	// when RunWorker is set. Defaults to 2m.
	WorkerJobTimeout time.Duration
	// Location is the campus time zone (CAMPUSFLOW_TIMEZONE, an IANA name
	// such as Asia/Dhaka or Europe/London). Timetable times are wall-clock
	// times in this zone. Defaults to UTC.
	Location *time.Location
	// SSO configures single sign-on (OpenID Connect); off unless
	// CAMPUSFLOW_OIDC_ISSUER and CAMPUSFLOW_OIDC_CLIENT_ID are set.
	SSO sso.Config
	// LoginBurst is how many sign-in attempts one client may make at once
	// before being limited to one every 6 seconds. Zero means 10.
	LoginBurst int
}

type BootstrapAdmin struct {
	Email    string
	Name     string
	Password string
}

// FromEnvironment reads settings from CAMPUSFLOW_* environment variables.
//
// Any setting can instead be read from a file by setting NAME_FILE to its
// path, as with Docker secrets mounted under /run/secrets. A trailing newline
// is removed. CAMPUSFLOW_DATABASE_PASSWORD(_FILE), when set, replaces the
// password in CAMPUSFLOW_DATABASE_URL so the URL itself holds no secret.
func FromEnvironment() (Config, error) {
	return load(os.Getenv, os.ReadFile)
}

func load(get func(string) string, read func(string) ([]byte, error)) (Config, error) {
	files := &fileLookup{get: get, read: read}
	cfg, err := fromLookup(files.lookup)
	if len(files.errs) > 0 {
		return Config{}, errors.Join(files.errs...)
	}
	return cfg, err
}

// fileLookup makes NAME fall back to the contents of the file named by
// NAME_FILE, collecting read errors instead of ignoring them.
type fileLookup struct {
	get  func(string) string
	read func(string) ([]byte, error)
	errs []error
}

func (f *fileLookup) lookup(name string) string {
	if value := f.get(name); value != "" {
		return value
	}
	path := f.get(name + "_FILE")
	if path == "" {
		return ""
	}
	data, err := f.read(path)
	if err != nil {
		f.errs = append(f.errs, fmt.Errorf("read %s_FILE: %w", name, err))
		return ""
	}
	return strings.TrimRight(string(data), "\r\n")
}

func fromLookup(get func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:      get("CAMPUSFLOW_HTTP_ADDR"),
		DatabaseURL:   get("CAMPUSFLOW_DATABASE_URL"),
		MigrationsDir: get("CAMPUSFLOW_MIGRATIONS_DIR"),
		SessionTTL:    auth.DefaultSessionTTL,
		JWTSecret:     []byte(get("CAMPUSFLOW_JWT_SECRET")),
		Bootstrap: BootstrapAdmin{
			Email:    get("CAMPUSFLOW_BOOTSTRAP_ADMIN_EMAIL"),
			Name:     get("CAMPUSFLOW_BOOTSTRAP_ADMIN_NAME"),
			Password: get("CAMPUSFLOW_BOOTSTRAP_ADMIN_PASSWORD"),
		},
	}
	cfg.SkipMigrations = get("CAMPUSFLOW_AUTO_MIGRATE") == "false"
	cfg.SSO = sso.Config{
		Issuer:               strings.TrimRight(get("CAMPUSFLOW_OIDC_ISSUER"), "/"),
		ClientID:             get("CAMPUSFLOW_OIDC_CLIENT_ID"),
		ClientSecret:         get("CAMPUSFLOW_OIDC_CLIENT_SECRET"),
		RedirectURL:          get("CAMPUSFLOW_OIDC_REDIRECT_URL"),
		Label:                get("CAMPUSFLOW_OIDC_LABEL"),
		RequireVerifiedEmail: get("CAMPUSFLOW_OIDC_REQUIRE_VERIFIED_EMAIL") != "false",
	}
	for _, domain := range strings.Split(get("CAMPUSFLOW_OIDC_ALLOWED_DOMAINS"), ",") {
		if domain = strings.ToLower(strings.TrimSpace(domain)); domain != "" {
			cfg.SSO.AllowedDomains = append(cfg.SSO.AllowedDomains, domain)
		}
	}
	if cfg.SSO.Enabled() {
		// CAMPUSFLOW_OIDC_INSECURE_HTTP_FOR_TESTING allows a plain-HTTP
		// development identity provider. Never set it in production.
		insecure := get("CAMPUSFLOW_OIDC_INSECURE_HTTP_FOR_TESTING") == "true"
		if !strings.HasPrefix(cfg.SSO.Issuer, "https://") && !insecure {
			return Config{}, errors.New("CAMPUSFLOW_OIDC_ISSUER must be an https:// URL")
		}
		if cfg.SSO.RedirectURL == "" {
			return Config{}, errors.New("CAMPUSFLOW_OIDC_REDIRECT_URL is required with single sign-on, e.g. https://campus.example/api/sso/callback")
		}
	}
	cfg.Location = time.UTC
	if name := get("CAMPUSFLOW_TIMEZONE"); name != "" {
		zone, err := time.LoadLocation(name)
		if err != nil {
			return Config{}, fmt.Errorf("CAMPUSFLOW_TIMEZONE: %q is not a known time zone (use a name like Asia/Dhaka)", name)
		}
		cfg.Location = zone
	}
	if raw := get("CAMPUSFLOW_TRUSTED_PROXIES"); raw != "" {
		for _, item := range strings.Split(raw, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if net.ParseIP(item) == nil {
				if _, _, err := net.ParseCIDR(item); err != nil {
					return Config{}, fmt.Errorf("CAMPUSFLOW_TRUSTED_PROXIES: %q is not an IP or CIDR", item)
				}
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, item)
		}
	}
	if password := get("CAMPUSFLOW_DATABASE_PASSWORD"); password != "" && cfg.DatabaseURL != "" {
		withPassword, err := setPassword(cfg.DatabaseURL, password)
		if err != nil {
			return Config{}, err
		}
		cfg.DatabaseURL = withPassword
	}
	cfg.MigratorDatabaseURL = get("CAMPUSFLOW_MIGRATOR_DATABASE_URL")
	if password := get("CAMPUSFLOW_MIGRATOR_DATABASE_PASSWORD"); password != "" && cfg.MigratorDatabaseURL != "" {
		withPassword, err := setPassword(cfg.MigratorDatabaseURL, password)
		if err != nil {
			return Config{}, errors.New("CAMPUSFLOW_MIGRATOR_DATABASE_URL must be a postgres:// URL with a user name to use CAMPUSFLOW_MIGRATOR_DATABASE_PASSWORD")
		}
		cfg.MigratorDatabaseURL = withPassword
	}
	cfg.ProxySecret = get("CAMPUSFLOW_PROXY_SECRET")
	cfg.RunWorker = get("CAMPUSFLOW_RUN_WORKER") == "true"
	cfg.WorkerJobTimeout = 2 * time.Minute
	if raw := get("CAMPUSFLOW_WORKER_JOB_TIMEOUT"); raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil || timeout <= 0 {
			return Config{}, fmt.Errorf("CAMPUSFLOW_WORKER_JOB_TIMEOUT must be a positive duration like 2m, got %q", raw)
		}
		cfg.WorkerJobTimeout = timeout
	}
	if cfg.ProxySecret != "" && len(cfg.ProxySecret) < 32 {
		return Config{}, errors.New("CAMPUSFLOW_PROXY_SECRET must be at least 32 characters (try: openssl rand -hex 32)")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.MigrationsDir == "" {
		cfg.MigrationsDir = "db/migrations"
	}
	if raw := get("CAMPUSFLOW_SESSION_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			return Config{}, fmt.Errorf("CAMPUSFLOW_SESSION_TTL must be a positive duration like 12h, got %q", raw)
		}
		cfg.SessionTTL = ttl
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("CAMPUSFLOW_JWT_SECRET must be set to at least 32 characters (try: openssl rand -hex 32)")
	}
	if cfg.Bootstrap.Email != "" {
		if cfg.Bootstrap.Password == "" {
			return Config{}, errors.New("CAMPUSFLOW_BOOTSTRAP_ADMIN_PASSWORD is required when CAMPUSFLOW_BOOTSTRAP_ADMIN_EMAIL is set")
		}
		if cfg.Bootstrap.Name == "" {
			cfg.Bootstrap.Name = "Administrator"
		}
	}
	return cfg, nil
}

// setPassword puts password into a postgres:// URL, replacing any there.
func setPassword(raw, password string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return "", errors.New("CAMPUSFLOW_DATABASE_URL must be a postgres:// URL with a user name to use CAMPUSFLOW_DATABASE_PASSWORD")
	}
	parsed.User = url.UserPassword(parsed.User.Username(), password)
	return parsed.String(), nil
}
