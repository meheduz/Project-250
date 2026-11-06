// Package academic serves departments, programs, courses, sections, terms,
// calendar events and course offerings.
package academic

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultMaxSessions applies to teachers nobody has set a limit for.
const defaultMaxSessions = 18

type Handler struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool, q: dbgen.New(pool)} }

type schoolInput struct {
	Name string `json:"name" binding:"required,max=120"`
	Code string `json:"code" binding:"required,min=2,max=20"`
}
type departmentInput struct {
	Name string `json:"name" binding:"required,max=120"`
	Code string `json:"code" binding:"required,min=2,max=20"`
	// SchoolID is 0 for a department or institute outside any school.
	SchoolID int64  `json:"school_id" binding:"min=0"`
	Kind     string `json:"kind" binding:"omitempty,oneof=department institute"`
}
type programInput struct {
	DepartmentID int64  `json:"department_id" binding:"required,min=1"`
	Name         string `json:"name" binding:"required,max=120"`
	Code         string `json:"code" binding:"required,min=2,max=20"`
	Level        string `json:"level" binding:"omitempty,oneof=undergraduate masters mphil phd"`
	Semesters    int32  `json:"semesters" binding:"min=0,max=20"`
}
type courseInput struct {
	DepartmentID int64   `json:"department_id" binding:"required,min=1"`
	Code         string  `json:"code" binding:"required,min=2,max=20"`
	Title        string  `json:"title" binding:"required,max=200"`
	Credits      float64 `json:"credits" binding:"required,gt=0,lte=12"`
	RequiresLab  bool    `json:"requires_lab"`
}
type sectionInput struct {
	ProgramID    int64  `json:"program_id" binding:"required,min=1"`
	Name         string `json:"name" binding:"required,max=60"`
	Semester     int32  `json:"semester" binding:"required,min=1,max=20"`
	StudentCount int32  `json:"student_count" binding:"required,min=1,max=1000"`
	Session      string `json:"session" binding:"max=20"`
}
type termInput struct {
	Name     string `json:"name" binding:"required,max=60"`
	StartsOn string `json:"starts_on" binding:"required,datetime=2006-01-02"`
	EndsOn   string `json:"ends_on" binding:"required,datetime=2006-01-02"`
}

func (t termInput) check() error {
	// The dates are already well formed, so they compare as text.
	if t.EndsOn <= t.StartsOn {
		return httpx.Invalid("a term must end after it starts")
	}
	return nil
}

type eventInput struct {
	Name string `json:"name" binding:"required,max=120"`
	Kind string `json:"kind" binding:"required,oneof=holiday deadline exam_period event"`
	Date string `json:"date" binding:"required,datetime=2006-01-02"`
}
type offeringInput struct {
	CourseID       int64  `json:"course_id" binding:"required,min=1"`
	SectionID      int64  `json:"section_id" binding:"required,min=1"`
	FacultyID      string `json:"faculty_id" binding:"required"`
	TermID         int64  `json:"term_id" binding:"required,min=1"`
	WeeklySessions int32  `json:"weekly_sessions" binding:"required,min=1,max=7"`
}

func or[T comparable](value, fallback T) T {
	var zero T
	if value == zero {
		return fallback
	}
	return value
}

// checkSemester keeps a section within its program's length.
func (h *Handler) checkSemester(ctx context.Context, in sectionInput) error {
	semesters, err := h.q.GetProgramSemesters(ctx, in.ProgramID)
	if err == pgx.ErrNoRows {
		return httpx.Invalid("the program does not exist")
	}
	if err == nil && in.Semester > semesters {
		return httpx.Invalid("the program has only " + strconv.Itoa(int(semesters)) + " semesters")
	}
	return err
}

func code(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
func text(value string) string { return strings.TrimSpace(value) }

// Routes lets every signed-in user read. admin guards the structure itself and
// scheduler guards offerings, which heads of department also plan.
func (h *Handler) Routes(router *gin.RouterGroup, admin, scheduler gin.HandlerFunc) {
	q := h.q

	router.GET("/schools", httpx.List(q.ListSchools))
	router.POST("/schools", admin, httpx.Create(func(ctx context.Context, in schoolInput) (dbgen.School, error) {
		return q.CreateSchool(ctx, dbgen.CreateSchoolParams{Name: text(in.Name), Code: code(in.Code)})
	}))
	router.PATCH("/schools/:id", admin, httpx.Update(func(ctx context.Context, id int64, in schoolInput) (dbgen.School, error) {
		return q.UpdateSchool(ctx, dbgen.UpdateSchoolParams{ID: id, Name: text(in.Name), Code: code(in.Code)})
	}))
	router.DELETE("/schools/:id", admin, httpx.Delete(q.DeleteSchool))

	router.GET("/departments", httpx.List(q.ListDepartments))
	router.POST("/departments", admin, httpx.Create(func(ctx context.Context, in departmentInput) (dbgen.CreateDepartmentRow, error) {
		return q.CreateDepartment(ctx, dbgen.CreateDepartmentParams{Name: text(in.Name), Code: code(in.Code), SchoolID: in.SchoolID, Kind: or(in.Kind, "department")})
	}))
	router.PATCH("/departments/:id", admin, httpx.Update(func(ctx context.Context, id int64, in departmentInput) (dbgen.UpdateDepartmentRow, error) {
		return q.UpdateDepartment(ctx, dbgen.UpdateDepartmentParams{ID: id, Name: text(in.Name), Code: code(in.Code), SchoolID: in.SchoolID, Kind: or(in.Kind, "department")})
	}))
	router.DELETE("/departments/:id", admin, httpx.Delete(q.DeleteDepartment))

	router.GET("/programs", httpx.List(q.ListPrograms))
	router.POST("/programs", admin, httpx.Create(func(ctx context.Context, in programInput) (dbgen.CreateProgramRow, error) {
		return q.CreateProgram(ctx, dbgen.CreateProgramParams{DepartmentID: in.DepartmentID, Name: text(in.Name), Code: code(in.Code), Level: or(in.Level, "undergraduate"), Semesters: or(in.Semesters, 8)})
	}))
	router.PATCH("/programs/:id", admin, httpx.Update(func(ctx context.Context, id int64, in programInput) (dbgen.UpdateProgramRow, error) {
		item, err := q.UpdateProgram(ctx, dbgen.UpdateProgramParams{ID: id, DepartmentID: in.DepartmentID, Name: text(in.Name), Code: code(in.Code), Level: or(in.Level, "undergraduate"), Semesters: or(in.Semesters, 8)})
		if err == pgx.ErrNoRows {
			err = httpx.Conflict("the program does not exist, or a section is beyond that many semesters")
		}
		return item, err
	}))
	router.DELETE("/programs/:id", admin, httpx.Delete(q.DeleteProgram))

	router.GET("/courses", httpx.List(q.ListCourses))
	router.POST("/courses", admin, httpx.Create(func(ctx context.Context, in courseInput) (dbgen.CreateCourseRow, error) {
		return q.CreateCourse(ctx, dbgen.CreateCourseParams{DepartmentID: in.DepartmentID, Code: code(in.Code), Title: text(in.Title), Credits: in.Credits, RequiresLab: in.RequiresLab})
	}))
	router.PATCH("/courses/:id", admin, httpx.Update(func(ctx context.Context, id int64, in courseInput) (dbgen.UpdateCourseRow, error) {
		return q.UpdateCourse(ctx, dbgen.UpdateCourseParams{ID: id, DepartmentID: in.DepartmentID, Code: code(in.Code), Title: text(in.Title), Credits: in.Credits, RequiresLab: in.RequiresLab})
	}))
	router.DELETE("/courses/:id", admin, httpx.Delete(q.DeleteCourse))

	router.GET("/sections", httpx.List(q.ListSections))
	router.POST("/sections", admin, httpx.Create(func(ctx context.Context, in sectionInput) (dbgen.CreateSectionRow, error) {
		if err := h.checkSemester(ctx, in); err != nil {
			return dbgen.CreateSectionRow{}, err
		}
		return q.CreateSection(ctx, dbgen.CreateSectionParams{ProgramID: in.ProgramID, Name: text(in.Name), Semester: in.Semester, StudentCount: in.StudentCount, Session: text(in.Session)})
	}))
	router.PATCH("/sections/:id", admin, httpx.Update(func(ctx context.Context, id int64, in sectionInput) (dbgen.UpdateSectionRow, error) {
		if err := h.checkSemester(ctx, in); err != nil {
			return dbgen.UpdateSectionRow{}, err
		}
		return q.UpdateSection(ctx, dbgen.UpdateSectionParams{ID: id, ProgramID: in.ProgramID, Name: text(in.Name), Semester: in.Semester, StudentCount: in.StudentCount, Session: text(in.Session)})
	}))
	router.DELETE("/sections/:id", admin, httpx.Delete(q.DeleteSection))

	router.GET("/students", scheduler, httpx.List(q.ListStudents))
	router.PUT("/students/:user", admin, h.enrol)
	router.DELETE("/students/:user", admin, h.unenrol)
	router.GET("/me/enrolment", h.enrolment)

	router.GET("/terms", httpx.List(q.ListTerms))
	router.POST("/terms", admin, httpx.Create(func(ctx context.Context, in termInput) (dbgen.CreateTermRow, error) {
		if err := in.check(); err != nil {
			return dbgen.CreateTermRow{}, err
		}
		return q.CreateTerm(ctx, dbgen.CreateTermParams{Name: text(in.Name), StartsOn: in.StartsOn, EndsOn: in.EndsOn})
	}))
	router.PATCH("/terms/:id", admin, httpx.Update(func(ctx context.Context, id int64, in termInput) (dbgen.UpdateTermRow, error) {
		if err := in.check(); err != nil {
			return dbgen.UpdateTermRow{}, err
		}
		return q.UpdateTerm(ctx, dbgen.UpdateTermParams{ID: id, Name: text(in.Name), StartsOn: in.StartsOn, EndsOn: in.EndsOn})
	}))
	router.DELETE("/terms/:id", admin, httpx.Delete(q.DeleteTerm))

	router.GET("/terms/:id/events", h.events)
	router.POST("/terms/:id/events", admin, h.createEvent)
	router.DELETE("/events/:id", admin, httpx.Delete(q.DeleteEvent))

	router.GET("/offerings", h.offerings)
	router.POST("/offerings", scheduler, httpx.Create(h.createOffering))
	router.DELETE("/offerings/:id", scheduler, httpx.Delete(q.DeleteOffering))
}

func (h *Handler) events(c *gin.Context) {
	if id, ok := httpx.ID(c, "id"); ok {
		items, err := h.q.ListEvents(c.Request.Context(), id)
		httpx.Reply(c, http.StatusOK, items, err)
	}
}

func (h *Handler) createEvent(c *gin.Context) {
	id, ok := httpx.ID(c, "id")
	if !ok {
		return
	}
	in, ok := httpx.Bind[eventInput](c)
	if !ok {
		return
	}
	if _, err := time.Parse(time.DateOnly, in.Date); err != nil {
		httpx.Fail(c, httpx.Invalid("invalid date"))
		return
	}
	item, err := h.q.CreateEvent(c.Request.Context(), dbgen.CreateEventParams{TermID: id, Name: text(in.Name), Kind: in.Kind, Date: in.Date})
	if err == pgx.ErrNoRows {
		err = httpx.Invalid("the term does not exist or the date is outside it")
	}
	httpx.Reply(c, http.StatusCreated, item, err)
}

func (h *Handler) offerings(c *gin.Context) {
	var term pgtype.Int8
	if value := c.Query("term_id"); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 {
			httpx.Fail(c, httpx.Invalid("invalid term_id"))
			return
		}
		term = pgtype.Int8{Int64: id, Valid: true}
	}
	items, err := h.q.ListOfferings(c.Request.Context(), term)
	httpx.Reply(c, http.StatusOK, items, err)
}

// createOffering assigns a teacher, keeping them within their weekly limit.
func (h *Handler) createOffering(ctx context.Context, in offeringInput) (dbgen.CreateOfferingRow, error) {
	var created dbgen.CreateOfferingRow
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		teacher, err := q.GetTeacher(ctx, in.FacultyID)
		if err == pgx.ErrNoRows || (err == nil && (!teacher.IsActive || (teacher.Role != "faculty" && teacher.Role != "hod"))) {
			return httpx.Invalid("the teacher must be an active faculty member or head of department")
		}
		if err != nil {
			return err
		}
		limit, err := q.GetMaxSessions(ctx, in.FacultyID)
		if err == pgx.ErrNoRows {
			limit, err = defaultMaxSessions, nil
		}
		if err != nil {
			return err
		}
		assigned, err := q.AssignedSessions(ctx, dbgen.AssignedSessionsParams{UserID: in.FacultyID, TermID: in.TermID})
		if err != nil {
			return err
		}
		if assigned+in.WeeklySessions > limit {
			return httpx.Conflict("this would give " + teacher.FullName + " more than " + strconv.Itoa(int(limit)) + " sessions a week")
		}
		created, err = q.CreateOffering(ctx, dbgen.CreateOfferingParams{
			CourseID: in.CourseID, SectionID: in.SectionID, FacultyID: in.FacultyID, TermID: in.TermID, WeeklySessions: in.WeeklySessions,
		})
		return err
	})
	return created, err
}
