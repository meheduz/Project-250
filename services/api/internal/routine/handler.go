package routine

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// Routes expects router to require login; the service decides who may see
// which section.
func (h *Handler) Routes(router *gin.RouterGroup) {
	router.GET("/sections/:id/routine", h.get)
	router.GET("/sections/:id/routine/pdf", h.pdf)
	router.GET("/me/routines", h.choices)
}

func ids(c *gin.Context) (section, term int64, ok bool) {
	section, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || section <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid section id"})
		return 0, 0, false
	}
	term, err = strconv.ParseInt(c.Query("term_id"), 10, 64)
	if err != nil || term <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "term_id is required"})
		return 0, 0, false
	}
	return section, term, true
}

func (h *Handler) load(c *gin.Context) (Routine, bool) {
	section, term, ok := ids(c)
	if !ok {
		return Routine{}, false
	}
	item, err := h.service.Get(c.Request.Context(), c.GetString("user_id"), c.GetString("role"), section, term)
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNotPublished):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	default:
		return item, true
	}
	return Routine{}, false
}

func (h *Handler) get(c *gin.Context) {
	if item, ok := h.load(c); ok {
		c.JSON(http.StatusOK, gin.H{"data": item})
	}
}

// filename is safe for a Content-Disposition header: letters, digits, dots,
// dashes and underscores only.
func filename(item Routine) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.':
			return r
		}
		return '_'
	}, fmt.Sprintf("routine-%s-%s", item.Section.Label, item.Term.Name))
	for strings.Contains(name, "__") {
		name = strings.ReplaceAll(name, "__", "_")
	}
	return strings.Trim(name, "_") + ".pdf"
}

func (h *Handler) pdf(c *gin.Context) {
	item, ok := h.load(c)
	if !ok {
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename(item)+`"`)
	c.Data(http.StatusOK, "application/pdf", PDF(item))
}

func (h *Handler) choices(c *gin.Context) {
	term, err := strconv.ParseInt(c.Query("term_id"), 10, 64)
	if err != nil || term <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "term_id is required"})
		return
	}
	items, err := h.service.Choices(c.Request.Context(), c.GetString("user_id"), c.GetString("role"), term)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}
