// Package httpx holds the request and error handling shared by the API's
// modules.
package httpx

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Role groups. Admins run the university's records, Schedulers also plan
// teaching, and Managers look after rooms and equipment.
var (
	Admins     = []string{"super_admin", "department_admin"}
	Schedulers = []string{"super_admin", "department_admin", "hod"}
	Managers   = []string{"super_admin", "department_admin", "facility_manager"}
)

// Is reports whether the signed-in user has one of roles.
func Is(c *gin.Context, roles []string) bool { return slices.Contains(roles, c.GetString("role")) }

// UserID is the signed-in user.
func UserID(c *gin.Context) string { return c.GetString("user_id") }

// Error is a failure the caller is told about as-is.
type Error struct {
	Status  int
	Message string
}

func (e Error) Error() string { return e.Message }

func Invalid(message string) error   { return Error{http.StatusBadRequest, message} }
func Forbidden(message string) error { return Error{http.StatusForbidden, message} }
func Missing(message string) error   { return Error{http.StatusNotFound, message} }
func Conflict(message string) error  { return Error{http.StatusConflict, message} }

// constraintMessages explains the constraints a user can run into.
var constraintMessages = map[string]string{
	"academic_terms_no_overlap":            "the term overlaps another term",
	"faculty_availability_no_overlap":      "the window overlaps another one on that day",
	"exams_section_no_overlap":             "the section already has an exam at that time",
	"facility_reservations_no_overlap":     "the room is already booked for part of that time",
	"equipment_loans_one_open":             "the item is already on loan",
	"student_profiles_registration_no_key": "another student has that registration number",
}

// classify turns database errors into responses without exposing them.
func classify(err error) (Error, bool) {
	var known Error
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &known):
		return known, true
	case errors.Is(err, pgx.ErrNoRows):
		return Error{http.StatusNotFound, "not found"}, true
	case !errors.As(err, &pgErr):
		return Error{}, false
	}
	message := constraintMessages[pgErr.ConstraintName]
	or := func(fallback string) string {
		if message != "" {
			return message
		}
		return fallback
	}
	switch pgErr.Code {
	case "23505":
		return Error{http.StatusConflict, or("a record with these values already exists")}, true
	case "23P01":
		return Error{http.StatusConflict, or("this overlaps an existing record")}, true
	case "23503":
		if strings.HasPrefix(pgErr.Message, "update or delete") {
			return Error{http.StatusConflict, "other records still use this, so it cannot be removed"}, true
		}
		return Error{http.StatusBadRequest, "a referenced record does not exist"}, true
	case "23514", "22003":
		return Error{http.StatusBadRequest, "a value is out of range"}, true
	case "22P02", "22007", "22008":
		return Error{http.StatusBadRequest, "a value has the wrong format"}, true
	}
	return Error{}, false
}

// Fail writes err as the response.
func Fail(c *gin.Context, err error) {
	known, ok := classify(err)
	if !ok {
		log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
		known = Error{http.StatusInternalServerError, "internal error"}
	}
	c.AbortWithStatusJSON(known.Status, gin.H{"error": known.Message})
}

// Bind reads the JSON body, checking its binding tags.
func Bind[T any](c *gin.Context) (T, bool) {
	var input T
	if err := c.ShouldBindJSON(&input); err != nil {
		Fail(c, Invalid("the request body is missing a field or has an invalid value"))
		return input, false
	}
	return input, true
}

// ID reads a positive integer path parameter.
func ID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		Fail(c, Invalid("invalid id"))
		return 0, false
	}
	return id, true
}

// Reply writes {"data": value}, or the error.
func Reply(c *gin.Context, status int, value any, err error) {
	if err != nil {
		Fail(c, err)
		return
	}
	c.JSON(status, gin.H{"data": value})
}

// Done answers 204, or the error. A change that matched no row is a 404.
func Done(c *gin.Context, rows int64, err error) {
	switch {
	case err != nil:
		Fail(c, err)
	case rows == 0:
		Fail(c, Missing("not found"))
	default:
		c.Status(http.StatusNoContent)
	}
}

// List serves every record of one kind.
func List[T any](list func(context.Context) ([]T, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := list(c.Request.Context())
		Reply(c, http.StatusOK, items, err)
	}
}

// Create binds a body and stores it.
func Create[In, Out any](create func(context.Context, In) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if input, ok := Bind[In](c); ok {
			item, err := create(c.Request.Context(), input)
			Reply(c, http.StatusCreated, item, err)
		}
	}
}

// Update binds a body and replaces the record named by :id.
func Update[In, Out any](update func(context.Context, int64, In) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := ID(c, "id")
		if !ok {
			return
		}
		if input, ok := Bind[In](c); ok {
			item, err := update(c.Request.Context(), id, input)
			Reply(c, http.StatusOK, item, err)
		}
	}
}

// Delete removes the record named by :id.
func Delete(remove func(context.Context, int64) (int64, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if id, ok := ID(c, "id"); ok {
			rows, err := remove(c.Request.Context(), id)
			Done(c, rows, err)
		}
	}
}

// Describe returns the user-facing message for err when it is a known
// validation or database constraint error, as Fail would send it.
func Describe(err error) (string, bool) {
	known, ok := classify(err)
	return known.Message, ok
}
