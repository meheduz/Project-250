package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/scheduler/solver"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Handler manages subscription links and serves the feeds.
type Handler struct {
	q    *dbgen.Queries
	zone *time.Location
	now  func() time.Time
}

func NewHandler(db dbgen.DBTX, zone *time.Location) *Handler {
	if zone == nil {
		zone = time.UTC
	}
	return &Handler{q: dbgen.New(db), zone: zone, now: time.Now}
}

// Routes registers link management for signed-in users on authenticated, and
// the feed itself on public: calendar apps fetch it without a session, so
// the unguessable token in the URL is the credential. guards run before the
// feed, such as a per-client rate limit.
func (h *Handler) Routes(authenticated, public *gin.RouterGroup, guards ...gin.HandlerFunc) {
	authenticated.GET("/calendar/feed", h.status)
	authenticated.POST("/calendar/feed", h.create)
	authenticated.DELETE("/calendar/feed", h.remove)
	public.GET("/calendar/:file", append(guards, h.feed)...)
}

type feedStatus struct {
	Active     bool       `json:"active"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	// Token is only returned when a link is created; it cannot be read again.
	Token string `json:"token,omitempty"`
}

func (h *Handler) status(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	row, err := h.q.GetCalendarFeed(c.Request.Context(), user)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusOK, gin.H{"data": feedStatus{}})
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": feedStatus{Active: true, CreatedAt: timePtr(row.CreatedAt), LastUsedAt: timePtr(row.LastUsedAt)}})
}

// create makes a new link, replacing (and so revoking) any existing one.
func (h *Handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	token, err := newToken()
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	created, err := h.q.SetCalendarFeed(c.Request.Context(), dbgen.SetCalendarFeedParams{UserID: user, TokenHash: hashToken(token)})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": feedStatus{Active: true, CreatedAt: timePtr(created), Token: token}})
}

func (h *Handler) remove(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	if _, err := h.q.DeleteCalendarFeed(c.Request.Context(), user); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) feed(c *gin.Context) {
	token, found := strings.CutSuffix(c.Param("file"), ".ics")
	if !found || len(token) < 40 || len(token) > 64 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx := c.Request.Context()
	owner, err := h.q.CalendarFeedOwner(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		// Same answer for unknown, revoked and deactivated, to reveal nothing.
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		log.Printf("calendar feed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	data, err := h.load(ctx, owner.ID, owner.FullName)
	if err != nil {
		log.Printf("calendar feed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	body := Build(data, h.zone, h.now()).Encode()
	c.Header("Cache-Control", "private, max-age=900")
	c.Header("Content-Disposition", `inline; filename="campusflow.ics"`)
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(body))
}

// load gathers everything in user's feed.
func (h *Handler) load(ctx context.Context, user pgtype.UUID, name string) (Data, error) {
	data := Data{OwnerName: name, Offerings: map[int64]Offering{}, Rooms: map[int64]string{}}
	offerings, err := h.q.CalendarOfferings(ctx, user)
	if err != nil {
		return data, err
	}
	for _, row := range offerings {
		data.Offerings[row.ID] = Offering{ID: row.ID, CourseCode: row.CourseCode, CourseTitle: row.CourseTitle, SectionName: row.SectionName, FacultyName: row.FacultyName}
	}
	rooms, err := h.q.CalendarFacilities(ctx)
	if err != nil {
		return data, err
	}
	for _, row := range rooms {
		data.Rooms[row.ID] = row.Name
	}
	terms, err := h.q.CalendarTerms(ctx)
	if err != nil {
		return data, err
	}
	for _, row := range terms {
		term := Term{ID: row.ID, Name: row.Name, StartsOn: row.StartsOn.Time, EndsOn: row.EndsOn.Time}
		if len(row.Sessions) > 0 && len(data.Offerings) > 0 {
			var sessions []solver.Assignment
			if err := json.Unmarshal(row.Sessions, &sessions); err != nil {
				return data, err
			}
			for _, s := range sessions {
				term.Sessions = append(term.Sessions, Session{OfferingID: s.OfferingID, Weekday: s.Slot.Weekday, Start: s.Slot.Start, End: s.Slot.End, RoomID: s.Slot.RoomID})
			}
		}
		data.Terms = append(data.Terms, term)
	}
	exams, err := h.q.CalendarExams(ctx, user)
	if err != nil {
		return data, err
	}
	for _, row := range exams {
		data.Exams = append(data.Exams, Exam{ID: row.ID, Start: row.StartsAt.Time, End: row.EndsAt.Time, CourseCode: row.CourseCode, Title: row.CourseTitle, Room: row.FacilityName})
	}
	bookings, err := h.q.CalendarReservations(ctx, user)
	if err != nil {
		return data, err
	}
	for _, row := range bookings {
		data.Bookings = append(data.Bookings, Booking{ID: row.ID, Start: row.StartsAt.Time, End: row.EndsAt.Time, Purpose: row.Purpose, Room: row.FacilityName})
	}
	events, err := h.q.CalendarAcademicEvents(ctx)
	if err != nil {
		return data, err
	}
	for _, row := range events {
		data.Events = append(data.Events, TermEvent{ID: row.ID, Name: row.Name, Kind: row.Kind, Date: row.EventDate.Time})
	}
	return data, nil
}

func currentUser(c *gin.Context) (pgtype.UUID, bool) {
	var user pgtype.UUID
	if err := user.Scan(httpx.UserID(c)); err != nil || !user.Valid {
		httpx.Fail(c, httpx.Forbidden("calendar links need a signed-in account"))
		return user, false
	}
	return user, true
}

// newToken is 32 random bytes, URL-safe: 43 characters.
func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func timePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time.UTC()
	return &t
}
