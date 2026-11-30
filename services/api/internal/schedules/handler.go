package schedules

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/jobs"
	"campusflow/services/scheduler/solver"
	"github.com/gin-gonic/gin"
)

// SchedulerRoles may queue and read timetable generation jobs.
var SchedulerRoles = []string{"super_admin", "department_admin", "hod"}

// maxBodyBytes caps a generation request; the job size limits fit well inside.
const maxBodyBytes = 8 << 20

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// Routes expects router to already require login and a scheduler role.
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.POST("/schedules/jobs", h.queue)
	router.POST("/terms/:id/generate", h.generate)
	router.GET("/schedules/jobs", h.list)
	router.GET("/schedules/jobs/:id", h.get)
	router.POST("/timetables", h.createTimetable)
	router.GET("/timetables", h.listTimetables)
	router.GET("/timetables/:id", h.getTimetable)
	router.PUT("/timetables/:id/sessions/:index", h.moveSession)
}

// ReviewRoutes expects approvers to require login and an approver role, and
// publishers a reviewer role.
func (h *Handler) ReviewRoutes(approvers, publishers *gin.RouterGroup) {
	approvers.POST("/timetables/:id/approve", h.review(true))
	approvers.POST("/timetables/:id/reject", h.review(false))
	publishers.POST("/timetables/:id/publish", h.publish)
}

// moveSession changes where one session of a draft takes place.
func (h *Handler) moveSession(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session index must be a whole number"})
		return
	}
	var slot domain.Slot
	if err := c.ShouldBindJSON(&slot); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "body must be a slot: weekday, start, end, room_id"})
		return
	}
	timetable, err := h.service.MoveSession(c.Request.Context(), id, index, slot)
	if err != nil {
		timetableError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": timetable})
}

// PublicRoutes expects router to require login only: every signed-in user may
// read the published timetable.
func (h *Handler) PublicRoutes(router *gin.RouterGroup) {
	router.GET("/terms/:id/timetable", h.published)
}

// UnavailableRoutes answers 503 when there is no database, because without
// one no worker could ever pick a job up.
func UnavailableRoutes(router *gin.RouterGroup) {
	router.POST("/schedules/jobs", unavailable)
	router.POST("/terms/:id/generate", unavailable)
	router.GET("/schedules/jobs", unavailable)
	router.GET("/schedules/jobs/:id", unavailable)
	router.POST("/timetables", unavailable)
	router.GET("/timetables", unavailable)
	router.GET("/timetables/:id", unavailable)
	router.PUT("/timetables/:id/sessions/:index", unavailable)
}

// UnavailableReviewRoutes mirrors ReviewRoutes without a database.
func UnavailableReviewRoutes(approvers, publishers *gin.RouterGroup) {
	approvers.POST("/timetables/:id/approve", unavailable)
	approvers.POST("/timetables/:id/reject", unavailable)
	publishers.POST("/timetables/:id/publish", unavailable)
}

// UnavailablePublicRoutes mirrors PublicRoutes without a database.
func UnavailablePublicRoutes(router *gin.RouterGroup) {
	router.GET("/terms/:id/timetable", unavailable)
}

func unavailable(c *gin.Context) {
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "timetables need PostgreSQL (set CAMPUSFLOW_DATABASE_URL) and a running scheduler worker"})
}

func (h *Handler) queue(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes))
	if err != nil {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body is too large"})
		return
	}
	var request jobs.Request
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	job, err := h.service.Queue(c.Request.Context(), c.GetString("user_id"), request)
	if errors.Is(err, jobs.ErrInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("queue schedule job: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Header("Location", "/api/v1/schedules/jobs/"+strconv.FormatInt(job.ID, 10))
	c.JSON(http.StatusAccepted, gin.H{"data": job})
}

func (h *Handler) get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	job, err := h.service.Get(c.Request.Context(), id)
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("get schedule job %d: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": job})
}

func (h *Handler) list(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	items, err := h.service.List(c.Request.Context(), limit, offset)
	if err != nil {
		log.Printf("list schedule jobs: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return id, true
}

func timetableError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrTimetableNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrJobNotCompleted), errors.Is(err, ErrTimetableExists), errors.Is(err, ErrWrongStatus):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, solver.ErrBadMove):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.As(err, new(BookingClashError)):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrOwnDraft):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNoteRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("timetable: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

func (h *Handler) createTimetable(c *gin.Context) {
	var body struct {
		JobID int64 `json:"job_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.JobID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_id is required"})
		return
	}
	item, err := h.service.CreateTimetable(c.Request.Context(), c.GetString("user_id"), body.JobID)
	if err != nil {
		timetableError(c, err)
		return
	}
	c.Header("Location", "/api/v1/timetables/"+strconv.FormatInt(item.ID, 10))
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func (h *Handler) listTimetables(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	items, err := h.service.ListTimetables(c.Request.Context(), limit, offset)
	if err != nil {
		timetableError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *Handler) getTimetable(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	item, err := h.service.GetTimetable(c.Request.Context(), id)
	if err != nil {
		timetableError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *Handler) review(approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		var body struct {
			Note string `json:"note"`
		}
		if c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&body); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
				return
			}
		}
		item, err := h.service.Review(c.Request.Context(), c.GetString("user_id"), c.GetString("role"), id, approve, body.Note)
		if err != nil {
			timetableError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": item})
	}
}

func (h *Handler) publish(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	item, err := h.service.Publish(c.Request.Context(), c.GetString("user_id"), id)
	if err != nil {
		timetableError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *Handler) published(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	item, err := h.service.PublishedTimetable(c.Request.Context(), id)
	if errors.Is(err, ErrTimetableNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no timetable is published for this term"})
		return
	}
	if err != nil {
		timetableError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
