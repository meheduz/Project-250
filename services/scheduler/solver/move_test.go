package solver

import (
	"errors"
	"strings"
	"testing"

	"campusflow/services/scheduler/domain"
)

func TestCheckMove(t *testing.T) {
	request := Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "a", SectionID: 1, RequiredSlots: 2, Students: 50},
			{ID: 2, FacultyID: "b", SectionID: 2, RequiredSlots: 1, Students: 30},
		},
		Rooms:       []domain.Room{{ID: 1, Capacity: 60}, {ID: 2, Capacity: 40}, {ID: 3, Capacity: 60, Laboratory: true}},
		Unavailable: []domain.Unavailability{{FacultyID: "a", Weekday: 5, Start: 0, End: 1440}},
	}
	at := func(day, start int, room int64) domain.Slot {
		return domain.Slot{Weekday: day, Start: start, End: start + 60, RoomID: room}
	}
	sessions := []Assignment{{1, at(1, 540, 1)}, {1, at(3, 540, 1)}, {2, at(1, 600, 2)}}
	cases := []struct {
		name  string
		index int
		slot  domain.Slot
		want  string
	}{
		{"free slot", 0, at(2, 540, 1), ""},
		{"unknown room", 0, at(2, 540, 9), "not available"},
		{"too small", 0, at(2, 540, 2), "seats 40"},
		{"teacher away", 0, at(5, 540, 1), "not available then"},
		{"same day twice", 0, at(3, 600, 1), "already has a session"},
		{"room taken", 2, at(1, 540, 1), "room is taken"},
		{"no such session", 7, at(2, 540, 1), "no session"},
	}
	for _, c := range cases {
		err := CheckMove(request, sessions, c.index, c.slot)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpected %v", c.name, err)
		case c.want != "" && (err == nil || !errors.Is(err, ErrBadMove) || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
	// Teacher clash: give offering 2 to teacher a.
	request.Offerings[1].FacultyID = "a"
	if err := CheckMove(request, sessions, 2, at(1, 540, 2)); err == nil || !strings.Contains(err.Error(), "teacher") {
		t.Errorf("teacher clash: %v", err)
	}
}
