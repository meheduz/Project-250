// Package calendar publishes each user's timetable, exams, bookings and term
// dates as an iCalendar (RFC 5545) feed that calendar apps subscribe to.
package calendar

import (
	"fmt"
	"strings"
	"time"
)

// Event is one calendar entry. Exactly one of the timing forms is used:
//   - AllDay: Date only (holidays, deadlines).
//   - Weekly: Start/End are local wall-clock times in the calendar's zone,
//     repeating weekly until Until, skipping Except dates.
//   - otherwise Start/End are instants, written in UTC.
type Event struct {
	UID         string
	Summary     string
	Location    string
	Description string
	Categories  string

	AllDay bool
	Date   time.Time

	Start, End time.Time

	Weekly bool
	Until  time.Time
	Except []time.Time
}

// Calendar is a feed's metadata and events.
type Calendar struct {
	Name     string
	Location *time.Location
	Events   []Event
	// Now is used for DTSTAMP.
	Now time.Time
	// Span is the period covered, used to describe the time zone.
	SpanStart, SpanEnd time.Time
}

const (
	dateFormat     = "20060102"
	localFormat    = "20060102T150405"
	utcFormat      = "20060102T150405Z"
	productID      = "-//CampusFlow//Calendar Feed//EN"
	maxLineOctets  = 75
	refreshPeriod  = "PT1H"
	contentPrefix  = "BEGIN:VCALENDAR"
	contentSuffix  = "END:VCALENDAR"
	uidDomainLabel = "@campusflow"
)

// Encode renders the calendar as text/calendar content with CRLF line endings.
func (c Calendar) Encode() string {
	var w writer
	zone := c.Location
	if zone == nil {
		zone = time.UTC
	}
	w.line(contentPrefix)
	w.line("VERSION:2.0")
	w.line("PRODID:" + productID)
	w.line("CALSCALE:GREGORIAN")
	w.line("METHOD:PUBLISH")
	w.prop("X-WR-CALNAME", c.Name)
	w.line("X-WR-TIMEZONE:" + zone.String())
	w.line("REFRESH-INTERVAL;VALUE=DURATION:" + refreshPeriod)
	w.line("X-PUBLISHED-TTL:" + refreshPeriod)
	if c.hasWeekly() {
		writeTimezone(&w, zone, c.SpanStart, c.SpanEnd)
	}
	stamp := c.Now.UTC().Format(utcFormat)
	for _, event := range c.Events {
		w.line("BEGIN:VEVENT")
		w.line("UID:" + event.UID + uidDomainLabel)
		w.line("DTSTAMP:" + stamp)
		switch {
		case event.AllDay:
			w.line("DTSTART;VALUE=DATE:" + event.Date.Format(dateFormat))
			w.line("DTEND;VALUE=DATE:" + event.Date.AddDate(0, 0, 1).Format(dateFormat))
			w.line("TRANSP:TRANSPARENT")
		case event.Weekly:
			tz := ";TZID=" + zone.String() + ":"
			w.line("DTSTART" + tz + event.Start.Format(localFormat))
			w.line("DTEND" + tz + event.End.Format(localFormat))
			w.line("RRULE:FREQ=WEEKLY;UNTIL=" + event.Until.UTC().Format(utcFormat))
			for _, day := range event.Except {
				w.line("EXDATE" + tz + day.Format(localFormat))
			}
		default:
			w.line("DTSTART:" + event.Start.UTC().Format(utcFormat))
			w.line("DTEND:" + event.End.UTC().Format(utcFormat))
		}
		w.prop("SUMMARY", event.Summary)
		w.prop("LOCATION", event.Location)
		w.prop("DESCRIPTION", event.Description)
		w.prop("CATEGORIES", event.Categories)
		w.line("END:VEVENT")
	}
	w.line(contentSuffix)
	return w.String()
}

func (c Calendar) hasWeekly() bool {
	for _, event := range c.Events {
		if event.Weekly {
			return true
		}
	}
	return false
}

// writeTimezone describes zone's UTC offsets over [from, to] as a VTIMEZONE
// with one component per actual offset change, taken from Go's time zone
// database. Listing each change, instead of guessing a recurrence rule, is
// valid RFC 5545 and correct for zones whose rules changed.
func writeTimezone(w *writer, zone *time.Location, from, to time.Time) {
	w.line("BEGIN:VTIMEZONE")
	w.line("TZID:" + zone.String())
	if from.IsZero() || !to.After(from) {
		from, to = time.Now().AddDate(-1, 0, 0), time.Now().AddDate(1, 0, 0)
	}
	// Start a little before the span so the first rule covers it.
	cursor := from.AddDate(0, 0, -7).In(zone)
	name, offset := cursor.Zone()
	component(w, cursor, offset, offset, name, isDaylight(zone, cursor))
	for day := cursor; day.Before(to); {
		next := day.Add(24 * time.Hour)
		_, nextOffset := next.Zone()
		if nextOffset != offset {
			change := findChange(day, next)
			newName, newOffset := change.Zone()
			component(w, change, offset, newOffset, newName, isDaylight(zone, change))
			offset = newOffset
		}
		day = next
	}
	w.line("END:VTIMEZONE")
}

// findChange narrows down to the minute when the offset changes in (a, b].
func findChange(a, b time.Time) time.Time {
	_, start := a.Zone()
	for b.Sub(a) > time.Minute {
		mid := a.Add(b.Sub(a) / 2)
		if _, offset := mid.Zone(); offset == start {
			a = mid
		} else {
			b = mid
		}
	}
	return b
}

// isDaylight reports whether t is in daylight saving time, judged against
// the zone's offsets in January and July.
func isDaylight(zone *time.Location, t time.Time) bool {
	_, jan := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, zone).Zone()
	_, jul := time.Date(t.Year(), 7, 1, 0, 0, 0, 0, zone).Zone()
	_, now := t.Zone()
	standard := min(jan, jul)
	return jan != jul && now != standard
}

func component(w *writer, at time.Time, from, to int, name string, daylight bool) {
	kind := "STANDARD"
	if daylight {
		kind = "DAYLIGHT"
	}
	w.line("BEGIN:" + kind)
	// DTSTART is local time before the change, as RFC 5545 requires.
	local := at.UTC().Add(time.Duration(from) * time.Second)
	w.line("DTSTART:" + local.Format(localFormat))
	w.line("TZOFFSETFROM:" + offsetText(from))
	w.line("TZOFFSETTO:" + offsetText(to))
	if name != "" && !strings.ContainsAny(name, "+-") {
		w.line("TZNAME:" + name)
	}
	w.line("END:" + kind)
}

func offsetText(seconds int) string {
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	return fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds%3600/60)
}

// writer collects content lines, folding them at 75 octets.
type writer struct{ b strings.Builder }

func (w *writer) prop(name, value string) {
	if value == "" {
		return
	}
	w.line(name + ":" + escape(value))
}

func (w *writer) line(text string) {
	// The first line holds 75 octets; continuation lines start with a space,
	// which counts, so they hold 74 more.
	limit := maxLineOctets
	for len(text) > limit {
		cut := limit
		// Never split a UTF-8 sequence.
		for cut > 0 && text[cut]&0xC0 == 0x80 {
			cut--
		}
		w.b.WriteString(text[:cut])
		w.b.WriteString("\r\n ")
		text = text[cut:]
		limit = maxLineOctets - 1
	}
	w.b.WriteString(text)
	w.b.WriteString("\r\n")
}

func (w *writer) String() string { return w.b.String() }

// escape applies RFC 5545 TEXT escaping.
func escape(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, ";", "\\;")
	value = strings.ReplaceAll(value, ",", "\\,")
	value = strings.ReplaceAll(value, "\r\n", "\\n")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, "\r", "\\n")
	return value
}
