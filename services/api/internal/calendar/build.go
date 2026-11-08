package calendar

import (
	"fmt"
	"sort"
	"time"
)

// Term is an academic term and the sessions of its published timetable.
type Term struct {
	ID               int64
	Name             string
	StartsOn, EndsOn time.Time // dates; only year, month and day are used
	Sessions         []Session
}

// Session is one weekly class from a published timetable. Start and End are
// minutes after midnight in the campus time zone; Weekday is 1 (Monday) to 7.
type Session struct {
	OfferingID int64
	Weekday    int
	Start, End int
	RoomID     int64
}

// Offering describes a class the user teaches or attends.
type Offering struct {
	ID          int64
	CourseCode  string
	CourseTitle string
	SectionName string
	FacultyName string
}

// Exam, Booking and TermEvent are the other entries a feed can hold.
type Exam struct {
	ID                int64
	Start, End        time.Time
	CourseCode, Title string
	Room              string
}

type Booking struct {
	ID         int64
	Start, End time.Time
	Purpose    string
	Room       string
}

type TermEvent struct {
	ID   int64
	Name string
	Kind string // holiday, deadline, exam_period, event
	Date time.Time
}

// Data is everything a user's feed is built from.
type Data struct {
	OwnerName string
	Terms     []Term
	Offerings map[int64]Offering // only the user's offerings
	Rooms     map[int64]string
	Exams     []Exam
	Bookings  []Booking
	Events    []TermEvent
}

// Build turns a user's data into a calendar in zone. Weekly classes repeat
// from the first matching weekday of the term to its last day, and skip the
// term's holidays.
func Build(data Data, zone *time.Location, now time.Time) Calendar {
	if zone == nil {
		zone = time.UTC
	}
	cal := Calendar{Name: "CampusFlow — " + data.OwnerName, Location: zone, Now: now}
	holidays := map[string]bool{}
	for _, event := range data.Events {
		if event.Kind == "holiday" {
			holidays[event.Date.Format(dateFormat)] = true
		}
		cal.Events = append(cal.Events, Event{
			UID:        fmt.Sprintf("term-event-%d", event.ID),
			Summary:    event.Name,
			Categories: kindLabel(event.Kind),
			AllDay:     true,
			Date:       event.Date,
		})
	}
	for _, term := range data.Terms {
		first := dateIn(term.StartsOn, zone)
		last := dateIn(term.EndsOn, zone)
		cal.extendSpan(first, last.AddDate(0, 0, 1))
		for _, session := range term.Sessions {
			offering, mine := data.Offerings[session.OfferingID]
			if !mine || session.Weekday < 1 || session.Weekday > 7 || session.End <= session.Start {
				continue
			}
			day := firstWeekday(first, session.Weekday)
			if day.After(last) {
				continue
			}
			start := at(day, session.Start)
			end := at(day, session.End)
			var except []time.Time
			for d := day; !d.After(last); d = d.AddDate(0, 0, 7) {
				if holidays[d.Format(dateFormat)] {
					except = append(except, at(d, session.Start))
				}
			}
			room := data.Rooms[session.RoomID]
			cal.Events = append(cal.Events, Event{
				UID:         fmt.Sprintf("class-%d-%d-%d-%d-%d", term.ID, session.OfferingID, session.Weekday, session.Start, session.RoomID),
				Summary:     offering.CourseCode + " " + offering.CourseTitle,
				Location:    room,
				Description: fmt.Sprintf("Section %s\nTeacher: %s\nTerm: %s", offering.SectionName, offering.FacultyName, term.Name),
				Categories:  "Class",
				Weekly:      true,
				Start:       start,
				End:         end,
				// The end of the term's last day, in the campus zone.
				Until:  last.AddDate(0, 0, 1).Add(-time.Second),
				Except: except,
			})
		}
	}
	for _, exam := range data.Exams {
		cal.Events = append(cal.Events, Event{
			UID:        fmt.Sprintf("exam-%d", exam.ID),
			Summary:    "Exam: " + exam.CourseCode + " " + exam.Title,
			Location:   exam.Room,
			Categories: "Exam",
			Start:      exam.Start,
			End:        exam.End,
		})
	}
	for _, booking := range data.Bookings {
		cal.Events = append(cal.Events, Event{
			UID:        fmt.Sprintf("booking-%d", booking.ID),
			Summary:    booking.Purpose,
			Location:   booking.Room,
			Categories: "Room booking",
			Start:      booking.Start,
			End:        booking.End,
		})
	}
	sort.SliceStable(cal.Events, func(i, j int) bool { return cal.Events[i].UID < cal.Events[j].UID })
	return cal
}

func (c *Calendar) extendSpan(from, to time.Time) {
	if c.SpanStart.IsZero() || from.Before(c.SpanStart) {
		c.SpanStart = from
	}
	if to.After(c.SpanEnd) {
		c.SpanEnd = to
	}
}

// dateIn is midnight of d's calendar date in zone.
func dateIn(d time.Time, zone *time.Location) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone)
}

// at is the wall-clock time minutes after midnight on day, correct even on
// days when the clocks change.
func at(day time.Time, minutes int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, day.Location())
}

// firstWeekday is the first day on or after from that falls on weekday
// (1 = Monday ... 7 = Sunday).
func firstWeekday(from time.Time, weekday int) time.Time {
	target := time.Weekday(weekday % 7) // Sunday is 0 in Go
	offset := (int(target) - int(from.Weekday()) + 7) % 7
	return from.AddDate(0, 0, offset)
}

func kindLabel(kind string) string {
	switch kind {
	case "holiday":
		return "Holiday"
	case "deadline":
		return "Deadline"
	case "exam_period":
		return "Exam period"
	default:
		return "Event"
	}
}
