package domain

type Offering struct {
	ID            int64
	FacultyID     string
	SectionID     int64
	RequiredSlots int
}

type Slot struct {
	Weekday int
	Start   int
	End     int
	RoomID  int64
}

func Overlaps(a, b Slot) bool {
	return a.Weekday == b.Weekday && a.Start < b.End && b.Start < a.End
}
