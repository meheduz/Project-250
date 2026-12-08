package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "campusdesk_session"
const issuer = "campusdesk"

//go:embed web
var assets embed.FS

type app struct {
	store       *Store
	signingKey  []byte
	location    *time.Location
	dummyHash   []byte
	downloadZip string
}

type claims struct {
	Version int `json:"ver"`
	jwt.RegisteredClaims
}

type httpError struct {
	status  int
	message string
}

func (e httpError) Error() string { return e.message }
func bad(message string) error    { return httpError{http.StatusBadRequest, message} }
func forbidden() error {
	return httpError{http.StatusForbidden, "You do not have access to this action."}
}
func unauthorized() error { return httpError{http.StatusUnauthorized, "Sign in to continue."} }
func notFound() error     { return httpError{http.StatusNotFound, "The requested record was not found."} }

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var clientError httpError
	if errors.As(err, &clientError) {
		writeJSON(w, clientError.status, map[string]string{"error": clientError.message})
		return
	}
	log.Printf("request error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "The server could not save or load this request."})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return bad("Check the submitted fields and try again.")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return bad("Submit one JSON object.")
	}
	return nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	location, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		log.Fatal(err)
	}
	password := env("ADMIN_PASSWORD", "12345678")
	if len(password) < 8 || len(password) > 72 {
		log.Fatal("ADMIN_PASSWORD must be 8 to 72 bytes")
	}
	demo, err := strconv.ParseBool(env("SEED_DEMO", "true"))
	if err != nil {
		log.Fatal("SEED_DEMO must be true or false")
	}
	store, err := openStore(env("DATA_FILE", "data/campusdesk.json"), password, demo, time.Now().In(location))
	if err != nil {
		log.Fatal(err)
	}
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) == 0 {
		// A random key invalidates existing sessions when this server restarts.
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			log.Fatal(err)
		}
	} else if len(key) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 bytes")
	}
	dummyHash, err := bcrypt.GenerateFromPassword([]byte("unused-invalid-password"), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	a := &app{store: store, location: location, signingKey: key, dummyHash: dummyHash, downloadZip: os.Getenv("PROJECT_ZIP")}
	address := env("HOST", "127.0.0.1") + ":" + env("PORT", "3000")
	server := &http.Server{
		Addr: address, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: time.Minute,
	}
	log.Printf("CampusDesk listening at http://%s", address)
	log.Fatal(server.ListenAndServe())
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/session", a.session)
	mux.HandleFunc("GET /api/workspace", a.workspace)
	mux.HandleFunc("PATCH /api/profile", a.profile)
	mux.HandleFunc("POST /api/users", a.change(a.createUser))
	mux.HandleFunc("DELETE /api/users/{id}", a.change(a.deleteUser))
	mux.HandleFunc("POST /api/departments", a.change(a.createDepartment))
	mux.HandleFunc("POST /api/batches", a.change(a.createBatch))
	mux.HandleFunc("POST /api/courses", a.change(a.saveCourse))
	mux.HandleFunc("POST /api/classes", a.change(a.saveClass))
	mux.HandleFunc("DELETE /api/classes/{id}", a.change(a.deleteClass))
	mux.HandleFunc("POST /api/notices", a.change(a.saveNotice))
	mux.HandleFunc("POST /api/attendance", a.change(a.saveAttendance))
	mux.HandleFunc("POST /api/results", a.change(a.saveResults))
	mux.HandleFunc("POST /api/registrations", a.change(a.saveRegistration))
	mux.HandleFunc("POST /api/registrations/import", a.change(a.importRegistrations))
	mux.HandleFunc("GET /api/registrations/template", a.registrationTemplate)
	mux.HandleFunc("POST /api/mail", a.change(a.sendMail))
	mux.HandleFunc("PATCH /api/mail/{id}", a.change(a.readMail))
	if a.downloadZip != "" {
		mux.HandleFunc("GET /download", func(w http.ResponseWriter, r *http.Request) {
			raw, err := assets.ReadFile("web/download.html")
			if err != nil {
				http.Error(w, "Download page unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(raw)
		})
		mux.HandleFunc("GET /download/university-management.zip", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Disposition", `attachment; filename="university-management.zip"`)
			http.ServeFile(w, r, a.downloadZip)
		})
	}
	web, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(web))
	mux.Handle("GET /assets/", files)
	mux.Handle("GET /app.js", files)
	mux.Handle("GET /styles.css", files)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/dashboard", "/users", "/notices", "/attendance", "/courses", "/results", "/registration", "/mail", "/profile":
			raw, err := fs.ReadFile(web, "index.html")
			if err != nil {
				http.Error(w, "Application shell unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
				writeError(w, forbidden())
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host) || strings.EqualFold(parsed.Host, r.Header.Get("X-Forwarded-Host"))
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var input struct{ Email, Password string }
	if err := decode(w, r, &input); err != nil {
		writeError(w, err)
		return
	}
	a.store.mu.RLock()
	var user User
	for _, u := range a.store.data.Users {
		if strings.EqualFold(u.Email, strings.TrimSpace(input.Email)) {
			user = a.store.data.user(u.ID)
			break
		}
	}
	hash := a.dummyHash
	if user.ID != "" {
		hash = []byte(a.store.data.Hashes[user.ID])
	}
	a.store.mu.RUnlock()
	if bcrypt.CompareHashAndPassword(hash, []byte(input.Password)) != nil || user.ID == "" {
		writeError(w, httpError{http.StatusUnauthorized, "Email or password is incorrect."})
		return
	}
	if err := a.setSession(w, r, user); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func isSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *app) setSession(w http.ResponseWriter, r *http.Request, user User) error {
	now := time.Now()
	expiry := now.Add(8 * time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Version: user.Version,
		RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: user.ID,
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiry)},
	}).SignedString(a.signingKey)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: isSecure(r),
		SameSite: http.SameSiteLaxMode, Expires: expiry, MaxAge: 8 * 60 * 60,
	})
	return nil
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Path: "/", HttpOnly: true, Secure: isSecure(r),
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) authenticate(r *http.Request, d *Data) (User, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return User{}, unauthorized()
	}
	c := &claims{}
	token, err := jwt.ParseWithClaims(cookie.Value, c, func(_ *jwt.Token) (any, error) {
		return a.signingKey, nil
	}, jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return User{}, unauthorized()
	}
	user := d.user(c.Subject)
	if user.ID == "" || user.Version != c.Version {
		return User{}, unauthorized()
	}
	return user, nil
}

func (a *app) session(w http.ResponseWriter, r *http.Request) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	user, err := a.authenticate(r, &a.store.data)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

type changeHandler func(http.ResponseWriter, *http.Request, *Data, User) (any, error)

func (a *app) change(handler changeHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.store.mu.RLock()
		_, err := a.authenticate(r, &a.store.data)
		a.store.mu.RUnlock()
		if err != nil {
			writeError(w, err)
			return
		}
		var result any
		err = a.store.apply(func(d *Data) error {
			user, err := a.authenticate(r, d)
			if err != nil {
				return err
			}
			result, err = handler(w, r, d, user)
			return err
		})
		if err != nil {
			writeError(w, err)
			return
		}
		if result == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func newID() string {
	var raw [12]byte
	_, _ = rand.Read(raw[:])
	return hex.EncodeToString(raw[:])
}

func manages(user User, dep string) bool {
	return dep != "" && (user.Role == admin || (user.Role == hod && user.DepartmentID == dep))
}

func departmentExists(d *Data, id string) bool {
	return slices.ContainsFunc(d.Departments, func(department Department) bool { return department.ID == id })
}

func batchIn(d *Data, batch, dep string) bool {
	return slices.ContainsFunc(d.Batches, func(b Batch) bool { return b.ID == batch && b.DepartmentID == dep })
}

func departmentFor(d *Data, user User, requested string) (string, error) {
	dep := user.DepartmentID
	if user.Role == admin {
		dep = requested
		if dep == "" && len(d.Departments) > 0 {
			dep = d.Departments[0].ID
		}
	}
	if requested != "" && requested != dep {
		return "", forbidden()
	}
	if !departmentExists(d, dep) {
		return "", notFound()
	}
	return dep, nil
}

func canReadCourse(user User, c Course, d *Data) bool {
	return c.ID != "" && (user.Role == admin || (user.DepartmentID == c.DepartmentID &&
		(user.Role != student || d.registered(c.ID, user.ID))))
}

func canWriteCourse(user User, c Course) bool {
	return c.ID != "" && (manages(user, c.DepartmentID) ||
		(user.Role == teacher && c.DepartmentID == user.DepartmentID && c.TeacherID == user.ID))
}

func attendanceWrite(user User, c Course) bool {
	return c.ID != "" && (manages(user, c.DepartmentID) || (user.Role == teacher && c.DepartmentID == user.DepartmentID))
}

func nowStamp(a *app) string { return time.Now().In(a.location).Format(time.RFC3339) }

func emailUsed(d *Data, email, except string) bool {
	return slices.ContainsFunc(d.Users, func(u User) bool { return u.ID != except && strings.EqualFold(u.Email, email) })
}

func normalizedEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	parts := strings.Split(value, "@")
	if len(parts) != 2 || parts[0] == "" || len(parts[1]) < 3 || !strings.Contains(parts[1], ".") ||
		strings.ContainsAny(value, " \t\r\n<>") || len(value) > 254 {
		return "", bad("Enter a valid email address.")
	}
	return value, nil
}

func validPassword(password string) error {
	if len(password) < 8 || len(password) > 72 {
		return bad("Use a password between 8 and 72 bytes.")
	}
	return nil
}

func validLength(value string, max int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= max
}

func requireManaged(d *Data, user User, dep string) error {
	if !manages(user, dep) {
		return forbidden()
	}
	if !departmentExists(d, dep) {
		return notFound()
	}
	return nil
}

func missingField(field string) error {
	return bad(fmt.Sprintf("Enter a valid %s.", field))
}
