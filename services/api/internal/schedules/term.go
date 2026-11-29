package schedules

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"

	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/jobs"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

const minutesPerDay = 24 * 60

// Grid is the weekly time grid to plan a term into. Times are minutes after
// midnight; weekdays run from 1 (Monday) to 7.
type Grid struct {
	Days    []int    `json:"days" binding:"required,min=1,max=7,unique,dive,min=1,max=7"`
	Periods []Period `json:"periods" binding:"required,min=1,max=24,dive"`
}

type Period struct {
	Start int `json:"start" binding:"min=0,max=1439"`
	End   int `json:"end" binding:"required,gtfield=Start,max=1440"`
}

// TermRequest builds a generation request from what is recorded for a term:
// its offerings, the active rooms and the teachers' availability.
func (s *Service) TermRequest(ctx context.Context, termID int64, grid Grid) (jobs.Request, error) {
	request := jobs.Request{TermID: termID}
	offerings, err := s.q.ListOfferings(ctx, pgtype.Int8{Int64: termID, Valid: true})
	if err != nil {
		return request, err
	}
	if len(offerings) == 0 {
		return request, fmt.Errorf("%w: the term has no course offerings", jobs.ErrInvalid)
	}
	for _, item := range offerings {
		request.Offerings = append(request.Offerings, domain.Offering{
			ID: item.ID, FacultyID: item.FacultyID, SectionID: item.SectionID,
			RequiredSlots: int(item.WeeklySessions), Students: int(item.StudentCount), NeedsLab: item.RequiresLab,
		})
	}

	// Each teacher's weekly limit: the lower of their own and their
	// department's. The solver refuses a request that breaks one; checking
	// here first names the teacher.
	limits, err := s.q.TermWeeklyLimits(ctx, termID)
	if err != nil {
		return request, err
	}
	load := map[string]int{}
	for _, item := range request.Offerings {
		load[item.FacultyID] += item.RequiredSlots
	}
	for _, teacher := range limits {
		request.Limits = append(request.Limits, domain.Workload{FacultyID: teacher.ID, MaxSessions: int(teacher.WeeklyLimit)})
		if load[teacher.ID] > int(teacher.WeeklyLimit) {
			return request, fmt.Errorf("%w: %s has %d sessions a week this term, more than their limit of %d; move an offering to another teacher or raise the limit",
				jobs.ErrInvalid, teacher.FullName, load[teacher.ID], teacher.WeeklyLimit)
		}
	}

	rooms, err := s.q.ListFacilities(ctx)
	if err != nil {
		return request, err
	}
	for _, room := range rooms {
		if !room.IsActive {
			continue
		}
		request.Rooms = append(request.Rooms, domain.Room{ID: room.ID, Capacity: int(room.Capacity), Laboratory: room.IsLaboratory})
		for _, day := range grid.Days {
			for _, period := range grid.Periods {
				request.Slots = append(request.Slots, domain.Slot{Weekday: day, Start: period.Start, End: period.End, RoomID: room.ID})
			}
		}
		if len(request.Slots) > jobs.MaxSlots {
			return request, fmt.Errorf("%w: too many room, day and period combinations", jobs.ErrInvalid)
		}
	}
	if len(request.Rooms) == 0 {
		return request, fmt.Errorf("%w: there are no active rooms", jobs.ErrInvalid)
	}

	windows, err := s.q.ListTermAvailability(ctx, termID)
	if err != nil {
		return request, err
	}
	available := map[string]map[int][]Period{}
	for _, w := range windows {
		if available[w.UserID] == nil {
			available[w.UserID] = map[int][]Period{}
		}
		day := int(w.Weekday)
		available[w.UserID][day] = append(available[w.UserID][day], Period{Start: int(w.StartMinute), End: int(w.EndMinute)})
	}
	for teacher, days := range available {
		for _, day := range grid.Days {
			for _, gap := range gaps(days[day]) {
				request.Unavailable = append(request.Unavailable, domain.Unavailability{FacultyID: teacher, Weekday: day, Start: gap.Start, End: gap.End})
			}
		}
	}
	preferences, err := s.q.ListTermPreferences(ctx, termID)
	if err != nil {
		return request, err
	}
	for _, p := range preferences {
		preference := domain.Preference{FacultyID: p.UserID, Weight: int(p.Weight)}
		for _, day := range p.PreferredWeekdays {
			preference.PreferredWeekdays = append(preference.PreferredWeekdays, int(day))
		}
		if p.PreferredStart.Valid && p.PreferredEnd.Valid {
			preference.PreferredStart, preference.PreferredEnd = int(p.PreferredStart.Int32), int(p.PreferredEnd.Int32)
		}
		request.Preferences = append(request.Preferences, preference)
	}
	return request, nil
}

// gaps returns the parts of a day outside the windows, which must not overlap.
// Windows that touch leave no gap between them.
func gaps(windows []Period) []Period {
	slices.SortFunc(windows, func(a, b Period) int { return a.Start - b.Start })
	var result []Period
	free := 0
	for _, w := range windows {
		if w.Start > free {
			result = append(result, Period{Start: free, End: w.Start})
		}
		free = w.End
	}
	if free < minutesPerDay {
		result = append(result, Period{Start: free, End: minutesPerDay})
	}
	return result
}

func (h *Handler) generate(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var grid Grid
	if err := c.ShouldBindJSON(&grid); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "give days (1-7) and periods with a start and a later end, in minutes"})
		return
	}
	ctx := c.Request.Context()
	request, err := h.service.TermRequest(ctx, id, grid)
	var job Job
	if err == nil {
		job, err = h.service.Queue(ctx, c.GetString("user_id"), request)
	}
	if errors.Is(err, jobs.ErrInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("generate timetable for term %d: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Header("Location", "/api/v1/schedules/jobs/"+strconv.FormatInt(job.ID, 10))
	c.JSON(http.StatusAccepted, gin.H{"data": job})
}
