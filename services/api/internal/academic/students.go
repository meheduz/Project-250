package academic

import (
	"net/http"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type enrolmentInput struct {
	RegistrationNo string `json:"registration_no" binding:"required,max=30"`
	SectionID      int64  `json:"section_id" binding:"required,min=1"`
}

// enrol records a student's registration number and section, replacing any
// recorded before.
func (h *Handler) enrol(c *gin.Context) {
	in, ok := httpx.Bind[enrolmentInput](c)
	if !ok {
		return
	}
	if text(in.RegistrationNo) == "" {
		httpx.Fail(c, httpx.Invalid("a registration number is required"))
		return
	}
	rows, err := h.q.Enrol(c.Request.Context(), dbgen.EnrolParams{
		UserID: c.Param("user"), RegistrationNo: code(in.RegistrationNo), SectionID: in.SectionID,
	})
	httpx.Done(c, rows, err)
}

func (h *Handler) unenrol(c *gin.Context) {
	rows, err := h.q.Unenrol(c.Request.Context(), c.Param("user"))
	httpx.Done(c, rows, err)
}

// enrolment is the signed-in user's own; data is null when none is recorded.
func (h *Handler) enrolment(c *gin.Context) {
	item, err := h.q.GetEnrolment(c.Request.Context(), httpx.UserID(c))
	if err == pgx.ErrNoRows {
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	httpx.Reply(c, http.StatusOK, item, err)
}
