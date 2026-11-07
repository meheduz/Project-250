package calendar

import (
	"strings"
	"testing"
	"time"
)

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestWeeklyClassSkipsHolidaysAndStopsAtTermEnd(t *testing.T) {
	london := mustZone(t, "Europe/London")
	data := Data{
		OwnerName: "Dr Rahman",
		Terms: []Term{{
			ID: 4, Name: "Spring 2027",
			// Fri 8 Jan to Fri 28 May 2027; British Summer Time starts 28 Mar.
			StartsOn: date(2027, 1, 8), EndsOn: date(2027, 5, 28),
			Sessions: []Session{
				{OfferingID: 7, Weekday: 1, Start: 9 * 60, End: 10*60 + 30, RoomID: 3},
				{OfferingID: 99, Weekday: 2, Start: 600, End: 660, RoomID: 3}, // not the user's
			},
		}},
		Offerings: map[int64]Offering{7: {ID: 7, CourseCode: "CSE101", CourseTitle: "Programming, Part 1", SectionName: "A", FacultyName: "Dr Rahman"}},
		Rooms:     map[int64]string{3: "Room 101"},
		Events:    []TermEvent{{ID: 1, Name: "Spring holiday", Kind: "holiday", Date: date(2027, 3, 29)}},
	}
	out := Build(data, london, time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)).Encode()

	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		// First Monday on or after Fri 8 Jan is 11 Jan, at 09:00 local.
		"DTSTART;TZID=Europe/London:20270111T090000\r\n",
		"DTEND;TZID=Europe/London:20270111T103000\r\n",
		// Until the end of 28 May in London, which is 22:59:59 UTC in summer.
		"RRULE:FREQ=WEEKLY;UNTIL=20270528T225959Z\r\n",
		// Easter Monday holiday is excluded at the class's local time.
		"EXDATE;TZID=Europe/London:20270329T090000\r\n",
		// Commas and semicolons in text are escaped.
		"SUMMARY:CSE101 Programming\\, Part 1\r\n",
		"LOCATION:Room 101\r\n",
		"BEGIN:VTIMEZONE\r\nTZID:Europe/London\r\n",
		"TZOFFSETFROM:+0000\r\nTZOFFSETTO:+0100\r\n",
		"BEGIN:DAYLIGHT\r\n",
		"DTSTART;VALUE=DATE:20270329\r\nDTEND;VALUE=DATE:20270330\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("feed is missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "class-4-99") {
		t.Error("feed contains a class the user does not teach or take")
	}
}

func TestTimezoneWithoutDaylightSaving(t *testing.T) {
	dhaka := mustZone(t, "Asia/Dhaka")
	data := Data{
		OwnerName: "Student",
		Terms: []Term{{ID: 1, Name: "T", StartsOn: date(2027, 1, 3), EndsOn: date(2027, 4, 30),
			Sessions: []Session{{OfferingID: 1, Weekday: 7, Start: 8 * 60, End: 9 * 60, RoomID: 1}}}},
		Offerings: map[int64]Offering{1: {CourseCode: "EEE201"}},
	}
	out := Build(data, dhaka, time.Now()).Encode()
	if !strings.Contains(out, "DTSTART;TZID=Asia/Dhaka:20270103T080000") {
		t.Errorf("Sunday class should start on Sun 3 Jan 08:00 local:\n%s", out)
	}
	if strings.Count(out, "BEGIN:STANDARD") != 1 || strings.Contains(out, "BEGIN:DAYLIGHT") || !strings.Contains(out, "TZOFFSETTO:+0600") {
		t.Errorf("Dhaka should be one fixed +06:00 offset:\n%s", out)
	}
}

func TestInstantsAreUTCAndLinesAreFolded(t *testing.T) {
	start := time.Date(2027, 2, 1, 9, 0, 0, 0, mustZone(t, "Asia/Dhaka"))
	data := Data{
		OwnerName: "X",
		Exams:     []Exam{{ID: 5, Start: start, End: start.Add(2 * time.Hour), CourseCode: "CSE101", Title: "Programming", Room: "Hall"}},
		Bookings:  []Booking{{ID: 9, Start: start, End: start.Add(time.Hour), Purpose: strings.Repeat("Départment meeting; ", 8), Room: "Room 2"}},
	}
	out := Build(data, time.UTC, time.Now()).Encode()
	if !strings.Contains(out, "DTSTART:20270201T030000Z") {
		t.Errorf("exam should be written in UTC:\n%s", out)
	}
	if strings.Contains(out, "BEGIN:VTIMEZONE") {
		t.Error("a feed without weekly events needs no VTIMEZONE")
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Fatalf("line longer than 75 octets: %q", line)
		}
	}
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	if !strings.Contains(unfolded, "SUMMARY:"+strings.Repeat("Départment meeting\\; ", 8)) {
		t.Errorf("folding or escaping broke the text:\n%s", unfolded)
	}
}

func TestFirstWeekday(t *testing.T) {
	friday := date(2027, 1, 8)
	for weekday, want := range map[int]int{1: 11, 5: 8, 6: 9, 7: 10} {
		if got := firstWeekday(friday, weekday).Day(); got != want {
			t.Errorf("weekday %d: expected Jan %d, got Jan %d", weekday, want, got)
		}
	}
}
