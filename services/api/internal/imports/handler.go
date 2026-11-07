package imports

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/scheduler/solver"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

// Routes expects router to require sign-in. Each import checks its own roles.
func (h *Handler) Routes(router *gin.RouterGroup, exporters gin.HandlerFunc) {
	router.GET("/imports", h.kinds)
	router.GET("/imports/:kind/template", h.template)
	router.POST("/imports/:kind", h.run)
	router.GET("/exports/timetable", exporters, h.exportTimetable)
}

// RowError is a problem with one line of the file.
type RowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// Result reports what an import did, or would do in a dry run.
type Result struct {
	Kind    string     `json:"kind"`
	DryRun  bool       `json:"dry_run"`
	Saved   bool       `json:"saved"`
	Rows    int        `json:"rows"`
	Created int        `json:"created"`
	Updated int        `json:"updated"`
	Errors  []RowError `json:"errors"`
}

func (h *Handler) kinds(c *gin.Context) {
	allowed := []Kind{}
	for _, kind := range Kinds {
		if httpx.Is(c, kind.Roles) {
			allowed = append(allowed, kind)
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": allowed})
}

func (h *Handler) template(c *gin.Context) {
	kind, ok := h.kind(c)
	if !ok {
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="campusflow-%s.csv"`, kind.Name))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(Template(kind.Columns)))
}

func (h *Handler) kind(c *gin.Context) (Kind, bool) {
	kind, found := Find(c.Param("kind"))
	if !found {
		httpx.Fail(c, httpx.Missing("unknown import type"))
		return Kind{}, false
	}
	if !httpx.Is(c, kind.Roles) {
		httpx.Fail(c, httpx.Forbidden("your role cannot import "+kind.Label))
		return Kind{}, false
	}
	return kind, true
}

// run accepts either a text/csv body (dry run with ?dry_run=true) or JSON
// {"csv": "...", "dry_run": true}, which is what the web app sends.
func (h *Handler) run(c *gin.Context) {
	kind, ok := h.kind(c)
	if !ok {
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpx.Fail(c, httpx.Error{Status: http.StatusRequestEntityTooLarge, Message: "the file is too large; split it"})
		return
	}
	data, dryRun := body, c.Query("dry_run") == "true"
	if !strings.HasPrefix(c.ContentType(), "text/csv") {
		var in struct {
			CSV    string `json:"csv"`
			DryRun bool   `json:"dry_run"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			httpx.Fail(c, httpx.Invalid(`send text/csv, or JSON with "csv" and "dry_run"`))
			return
		}
		data, dryRun = []byte(in.CSV), in.DryRun
	}
	rows, err := parse(data, kind.Columns)
	if err != nil {
		httpx.Fail(c, httpx.Invalid(err.Error()))
		return
	}
	result, err := h.apply(c.Request.Context(), kind, rows, dryRun)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	status := http.StatusOK
	if len(result.Errors) > 0 {
		status = http.StatusUnprocessableEntity
	}
	c.JSON(status, gin.H{"data": result})
}

// apply runs every row in one transaction, each inside a savepoint so that a
// failing row does not stop the others from being checked. The transaction
// commits only when no row failed and this is not a dry run.
func (h *Handler) apply(ctx context.Context, kind Kind, rows []Row, dryRun bool) (Result, error) {
	result := Result{Kind: kind.Name, DryRun: dryRun, Rows: len(rows), Errors: []RowError{}}
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, row := range rows {
		if len(result.Errors) >= MaxErrors {
			result.Errors = append(result.Errors, RowError{Line: row.Line, Message: fmt.Sprintf("stopped after %d errors", MaxErrors)})
			break
		}
		if err := missing(row, kind.Columns); err != nil {
			result.Errors = append(result.Errors, RowError{Line: row.Line, Message: err.Error()})
			continue
		}
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			return result, err
		}
		created, err := kind.apply(ctx, savepoint, row)
		if err != nil {
			_ = savepoint.Rollback(ctx)
			message, known := httpx.Describe(err)
			if !known {
				if isInfrastructure(err) {
					return result, err
				}
				message = err.Error()
			}
			result.Errors = append(result.Errors, RowError{Line: row.Line, Message: message})
			continue
		}
		if err := savepoint.Commit(ctx); err != nil {
			return result, err
		}
		if created {
			result.Created++
		} else {
			result.Updated++
		}
	}
	if len(result.Errors) > 0 || dryRun {
		return result, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	result.Saved = true
	return result, nil
}

// isInfrastructure separates database or connection failures, which should
// abort the import with a 500, from row problems, which are reported.
func isInfrastructure(err error) bool {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		// Class 22 (data) and 23 (constraint) are row problems.
		state := pgErr.SQLState()
		return !strings.HasPrefix(state, "22") && !strings.HasPrefix(state, "23")
	}
	// Errors built by the kinds themselves (unknown codes, bad values).
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, pgx.ErrTxClosed)
}

// exportTimetable writes a term's published timetable as CSV, one row per
// weekly class, ready to load into a student information system.
func (h *Handler) exportTimetable(c *gin.Context) {
	term, err := strconv.ParseInt(c.Query("term_id"), 10, 64)
	if err != nil || term <= 0 {
		httpx.Fail(c, httpx.Invalid("term_id is required"))
		return
	}
	ctx := c.Request.Context()
	var termName string
	var raw []byte
	err = h.pool.QueryRow(ctx, `SELECT t.name, tt.sessions FROM timetables tt JOIN academic_terms t ON t.id = tt.term_id
		WHERE tt.term_id = $1 AND tt.status = 'published'`, term).Scan(&termName, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, httpx.Missing("no timetable is published for this term"))
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var sessions []solver.Assignment
	if err := json.Unmarshal(raw, &sessions); err != nil {
		httpx.Fail(c, err)
		return
	}
	type offering struct{ course, title, program, session, section, email, teacher string }
	offerings := map[int64]offering{}
	rows, err := h.pool.Query(ctx, `SELECT o.id, c.code, c.title, p.code, s.session, s.name, u.email, u.full_name
		FROM course_offerings o JOIN courses c ON c.id = o.course_id
		JOIN student_sections s ON s.id = o.section_id JOIN programs p ON p.id = s.program_id
		JOIN users u ON u.id = o.faculty_id WHERE o.term_id = $1`, term)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	for rows.Next() {
		var id int64
		var o offering
		if err := rows.Scan(&id, &o.course, &o.title, &o.program, &o.session, &o.section, &o.email, &o.teacher); err != nil {
			rows.Close()
			httpx.Fail(c, err)
			return
		}
		offerings[id] = o
	}
	rows.Close()
	rooms := map[int64][2]string{}
	roomRows, err := h.pool.Query(ctx, `SELECT id, code, name FROM facilities`)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	for roomRows.Next() {
		var id int64
		var code, name string
		if err := roomRows.Scan(&id, &code, &name); err != nil {
			roomRows.Close()
			httpx.Fail(c, err)
			return
		}
		rooms[id] = [2]string{code, name}
	}
	roomRows.Close()

	slices.SortFunc(sessions, func(a, b solver.Assignment) int {
		if a.Slot.Weekday != b.Slot.Weekday {
			return a.Slot.Weekday - b.Slot.Weekday
		}
		return a.Slot.Start - b.Slot.Start
	})
	var out bytes.Buffer
	out.WriteString("\xEF\xBB\xBF") // lets Excel detect UTF-8
	w := csv.NewWriter(&out)
	_ = w.Write([]string{"term", "weekday", "day", "start", "end", "course_code", "course_title", "program_code", "session", "section", "faculty_email", "faculty_name", "room_code", "room_name"})
	days := []string{"", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	for _, s := range sessions {
		o := offerings[s.OfferingID]
		room := rooms[s.Slot.RoomID]
		day := ""
		if s.Slot.Weekday >= 1 && s.Slot.Weekday <= 7 {
			day = days[s.Slot.Weekday]
		}
		_ = w.Write(safeRow([]string{termName, fmt.Sprint(s.Slot.Weekday), day, clock(s.Slot.Start), clock(s.Slot.End),
			o.course, o.title, o.program, o.session, o.section, o.email, o.teacher, room[0], room[1]}))
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Printf("export timetable: %v", err)
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="timetable-term-%d.csv"`, term))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", out.Bytes())
}

func clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// safeRow stops spreadsheet formula injection: a cell starting with = + - @
// (or a tab or carriage return) is prefixed with an apostrophe so Excel and
// Google Sheets show it as text instead of running it.
func safeRow(values []string) []string {
	for i, value := range values {
		if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
			values[i] = "'" + value
		}
	}
	return values
}
