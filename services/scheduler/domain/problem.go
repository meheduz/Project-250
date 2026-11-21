package domain

// Offering is a course section that needs RequiredSlots weekly sessions.
type Offering struct {
	ID            int64  `json:"id"`
	FacultyID     string `json:"faculty_id"`
	SectionID     int64  `json:"section_id"`
	RequiredSlots int    `json:"required_slots"`
	// Students is the section size; 0 means unknown and skips the capacity check.
	Students int `json:"students,omitempty"`
	// NeedsLab requires a laboratory room.
	NeedsLab bool `json:"needs_lab,omitempty"`
}

// Slot is a room at a time on a weekday. Start and End are periods or minutes.
type Slot struct {
	Weekday int   `json:"weekday"`
	Start   int   `json:"start"`
	End     int   `json:"end"`
	RoomID  int64 `json:"room_id"`
}

// Room describes what a room can hold.
type Room struct {
	ID         int64 `json:"id"`
	Capacity   int   `json:"capacity"`
	Laboratory bool  `json:"laboratory"`
}

// Unavailability is a time a faculty member cannot teach.
type Unavailability struct {
	FacultyID string `json:"faculty_id"`
	Weekday   int    `json:"weekday"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
}

// Workload caps how many sessions a week a faculty member may teach.
type Workload struct {
	FacultyID   string `json:"faculty_id"`
	MaxSessions int    `json:"max_sessions"`
}

// Preference describes a soft teaching preference. A solution may violate it,
// but the optimizer assigns a penalty so better-fitting solutions win.
type Preference struct {
	FacultyID         string `json:"faculty_id"`
	PreferredWeekdays []int  `json:"preferred_weekdays,omitempty"`
	PreferredStart    int    `json:"preferred_start,omitempty"`
	PreferredEnd      int    `json:"preferred_end,omitempty"`
	Weight            int    `json:"weight,omitempty"`
}

func Overlaps(a, b Slot) bool {
	return a.Weekday == b.Weekday && a.Start < b.End && b.Start < a.End
}

// Blocks reports whether the unavailability covers any part of the slot.
func (u Unavailability) Blocks(slot Slot) bool {
	return u.Weekday == slot.Weekday && u.Start < slot.End && slot.Start < u.End
}
