// Package routine turns a term's published timetable into the weekly routine
// of one section: a days-by-periods grid naming each class's course, room and
// teacher, as students and teachers read it, with a PDF copy to download.
package routine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/scheduler/solver"
	"github.com/jackc/pgx/v5"
)

var (
	ErrNotFound     = errors.New("section or term not found")
	ErrNotPublished = errors.New("no timetable is published for this term")
	ErrForbidden    = errors.New("only this section's students and teachers can see its routine")
)

// StaffRoles see every section's routine; other users see only the sections
// they study in or teach.
var StaffRoles = []string{"super_admin", "department_admin", "hod"}

// Source is the slice of the generated queries the routine reads.
type Source interface {
	RoutineSection(ctx context.Context, id int64) (dbgen.RoutineSectionRow, error)
	RoutineTerm(ctx context.Context, id int64) (dbgen.RoutineTermRow, error)
	RoutineOfferings(ctx context.Context, arg dbgen.RoutineOfferingsParams) ([]dbgen.RoutineOfferingsRow, error)
	RoutineRooms(ctx context.Context, ids []int64) ([]dbgen.RoutineRoomsRow, error)
	RoutineStudentSection(ctx context.Context, userID string) (int64, error)
	RoutineTaughtSections(ctx context.Context, arg dbgen.RoutineTaughtSectionsParams) ([]dbgen.RoutineTaughtSectionsRow, error)
	GetPublishedTimetable(ctx context.Context, termID int64) (dbgen.Timetable, error)
}

type Section struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	Program    string `json:"program_name"`
	Department string `json:"department_name"`
	Semester   int    `json:"semester"`
}

type Term struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Entry is one class of the week.
type Entry struct {
	OfferingID  int64  `json:"offering_id"`
	Weekday     int    `json:"weekday"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	CourseCode  string `json:"course_code"`
	CourseTitle string `json:"course_title"`
	Teacher     string `json:"teacher"`
	RoomCode    string `json:"room_code"`
	RoomName    string `json:"room_name"`
}

// Period is one column of the grid: a distinct class time.
type Period struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Day is one row of the grid. Cells has one list per period; most are empty
// or hold one class.
type Day struct {
	Weekday int       `json:"weekday"`
	Name    string    `json:"name"`
	Cells   [][]Entry `json:"cells"`
}

type Routine struct {
	Section     Section   `json:"section"`
	Term        Term      `json:"term"`
	PublishedAt time.Time `json:"published_at"`
	Periods     []Period  `json:"periods"`
	Days        []Day     `json:"days"`
	Entries     []Entry   `json:"entries"`
}

// Choice is a section a user may open the routine of.
type Choice struct {
	SectionID int64  `json:"section_id"`
	Label     string `json:"label"`
}

type Service struct{ q Source }

func NewService(q Source) *Service { return &Service{q: q} }

var weekdays = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

func weekdayName(day int) string {
	if day >= 1 && day <= len(weekdays) {
		return weekdays[day-1]
	}
	return fmt.Sprintf("Day %d", day)
}

// dayOrder puts Sunday first, as Bangladeshi universities' weeks run from
// Sunday to Thursday.
func dayOrder(day int) int { return day % 7 }

func label(program, name, session string) string {
	text := program + " " + name
	if session != "" {
		text += " (" + session + ")"
	}
	return text
}

func isStaff(role string) bool {
	for _, item := range StaffRoles {
		if item == role {
			return true
		}
	}
	return false
}

// Get builds the routine of a section for a term, if user may see it.
func (s *Service) Get(ctx context.Context, user, role string, sectionID, termID int64) (Routine, error) {
	section, err := s.q.RoutineSection(ctx, sectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Routine{}, ErrNotFound
	}
	if err != nil {
		return Routine{}, err
	}
	term, err := s.q.RoutineTerm(ctx, termID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Routine{}, ErrNotFound
	}
	if err != nil {
		return Routine{}, err
	}
	offerings, err := s.q.RoutineOfferings(ctx, dbgen.RoutineOfferingsParams{TermID: termID, SectionID: sectionID})
	if err != nil {
		return Routine{}, err
	}
	if err := s.allowed(ctx, user, role, sectionID, offerings); err != nil {
		return Routine{}, err
	}
	timetable, err := s.q.GetPublishedTimetable(ctx, termID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Routine{}, ErrNotPublished
	}
	if err != nil {
		return Routine{}, err
	}
	var sessions []solver.Assignment
	if err := json.Unmarshal(timetable.Sessions, &sessions); err != nil {
		return Routine{}, fmt.Errorf("decode timetable %d: %w", timetable.ID, err)
	}

	byID := map[int64]dbgen.RoutineOfferingsRow{}
	for _, item := range offerings {
		byID[item.ID] = item
	}
	var mine []solver.Assignment
	var roomIDs []int64
	for _, session := range sessions {
		if _, ok := byID[session.OfferingID]; ok {
			mine = append(mine, session)
			roomIDs = append(roomIDs, session.Slot.RoomID)
		}
	}
	rooms := map[int64]dbgen.RoutineRoomsRow{}
	if len(roomIDs) > 0 {
		rows, err := s.q.RoutineRooms(ctx, roomIDs)
		if err != nil {
			return Routine{}, err
		}
		for _, row := range rows {
			rooms[row.ID] = row
		}
	}
	entries := make([]Entry, 0, len(mine))
	for _, session := range mine {
		offering := byID[session.OfferingID]
		room, ok := rooms[session.Slot.RoomID]
		if !ok {
			room = dbgen.RoutineRoomsRow{Code: fmt.Sprintf("Room %d", session.Slot.RoomID)}
		}
		entries = append(entries, Entry{
			OfferingID: offering.ID, Weekday: session.Slot.Weekday, Start: session.Slot.Start, End: session.Slot.End,
			CourseCode: offering.CourseCode, CourseTitle: offering.CourseTitle, Teacher: offering.FacultyName,
			RoomCode: room.Code, RoomName: room.Name,
		})
	}
	periods, days := Grid(entries)
	return Routine{
		Section: Section{
			ID: section.ID, Label: label(section.ProgramCode, section.Name, section.Session),
			Program: section.ProgramName, Department: section.DepartmentName, Semester: int(section.Semester),
		},
		Term:        Term{ID: term.ID, Name: term.Name},
		PublishedAt: timetable.PublishedAt.Time.UTC(),
		Periods:     periods, Days: days, Entries: entries,
	}, nil
}

// allowed lets staff see every routine, a student their own section's and a
// teacher the routine of any section they teach in the term.
func (s *Service) allowed(ctx context.Context, user, role string, sectionID int64, offerings []dbgen.RoutineOfferingsRow) error {
	if isStaff(role) {
		return nil
	}
	switch role {
	case "student":
		section, err := s.q.RoutineStudentSection(ctx, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		if section == sectionID {
			return nil
		}
	case "faculty":
		for _, item := range offerings {
			if item.FacultyID == user {
				return nil
			}
		}
	}
	return ErrForbidden
}

// Choices lists the sections whose routine user may open for a term: every
// section is open to staff, who pick from the section list instead, so they
// get none here.
func (s *Service) Choices(ctx context.Context, user, role string, termID int64) ([]Choice, error) {
	result := []Choice{}
	switch role {
	case "student":
		id, err := s.q.RoutineStudentSection(ctx, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		section, err := s.q.RoutineSection(ctx, id)
		if err != nil {
			return nil, err
		}
		result = append(result, Choice{SectionID: id, Label: label(section.ProgramCode, section.Name, section.Session)})
	case "faculty", "hod", "department_admin", "super_admin":
		rows, err := s.q.RoutineTaughtSections(ctx, dbgen.RoutineTaughtSectionsParams{TermID: termID, FacultyID: user})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			result = append(result, Choice{SectionID: row.ID, Label: label(row.ProgramCode, row.Name, row.Session)})
		}
	}
	return result, nil
}

// Grid lays entries out as days (Sunday first) by distinct class times.
func Grid(entries []Entry) ([]Period, []Day) {
	seenPeriod := map[Period]bool{}
	seenDay := map[int]bool{}
	periods := []Period{}
	var dayNumbers []int
	for _, item := range entries {
		period := Period{item.Start, item.End}
		if !seenPeriod[period] {
			seenPeriod[period] = true
			periods = append(periods, period)
		}
		if !seenDay[item.Weekday] {
			seenDay[item.Weekday] = true
			dayNumbers = append(dayNumbers, item.Weekday)
		}
	}
	sort.Slice(periods, func(i, j int) bool {
		if periods[i].Start != periods[j].Start {
			return periods[i].Start < periods[j].Start
		}
		return periods[i].End < periods[j].End
	})
	sort.Slice(dayNumbers, func(i, j int) bool { return dayOrder(dayNumbers[i]) < dayOrder(dayNumbers[j]) })
	column := map[Period]int{}
	for i, period := range periods {
		column[period] = i
	}
	days := make([]Day, 0, len(dayNumbers))
	row := map[int]int{}
	for i, number := range dayNumbers {
		row[number] = i
		cells := make([][]Entry, len(periods))
		for j := range cells {
			cells[j] = []Entry{}
		}
		days = append(days, Day{Weekday: number, Name: weekdayName(number), Cells: cells})
	}
	sorted := append([]Entry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CourseCode < sorted[j].CourseCode })
	for _, item := range sorted {
		cell := &days[row[item.Weekday]].Cells[column[Period{item.Start, item.End}]]
		*cell = append(*cell, item)
	}
	return periods, days
}

// Clock writes minutes after midnight as HH:MM.
func Clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }
