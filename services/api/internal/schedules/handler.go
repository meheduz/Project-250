package schedules

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"campusflow/services/scheduler/jobs"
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
	router.GET("/schedules/jobs", h.list)
	router.GET("/schedules/jobs/:id", h.get)
}

// UnavailableRoutes answers 503 when there is no database, because without
// one no worker could ever pick a job up.
func UnavailableRoutes(router *gin.RouterGroup) {
	unavailable := func(c *gin.Context) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "timetable generation needs PostgreSQL (set CAMPUSFLOW_DATABASE_URL) and a running scheduler worker"})
	}
	router.POST("/schedules/jobs", unavailable)
	router.GET("/schedules/jobs", unavailable)
	router.GET("/schedules/jobs/:id", unavailable)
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
