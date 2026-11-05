package solver

import (
	"context"
	"errors"
	"testing"
	"time"

	"campusflow/services/scheduler/domain"
)

// checkTimetable fails the test if any hard rule is broken in result.
func checkTimetable(t *testing.T, request Request, result Result) {
	t.Helper()
	offerings := map[int64]domain.Offering{}
	want := 0
	for _, offering := range request.Offerings {
		offerings[offering.ID] = offering
		want += offering.RequiredSlots
	}
	if len(result.Assignments) != want {
		t.Fatalf("expected %d sessions, got %d", want, len(result.Assignments))
	}
	for i, a := range result.Assignments {
		for _, b := range result.Assignments[i+1:] {
			if !domain.Overlaps(a.Slot, b.Slot) {
				if a.OfferingID == b.OfferingID && a.Slot.Weekday == b.Slot.Weekday {
					t.Fatalf("offering %d has two sessions on day %d", a.OfferingID, a.Slot.Weekday)
				}
				continue
			}
			oa, ob := offerings[a.OfferingID], offerings[b.OfferingID]
			switch {
			case a.Slot.RoomID == b.Slot.RoomID:
				t.Fatalf("room %d double-booked: %+v and %+v", a.Slot.RoomID, a, b)
			case oa.FacultyID == ob.FacultyID:
				t.Fatalf("faculty %s double-booked: %+v and %+v", oa.FacultyID, a, b)
			case oa.SectionID == ob.SectionID:
				t.Fatalf("section %d double-booked: %+v and %+v", oa.SectionID, a, b)
			}
		}
	}
}

func TestParallelSectionsShareATimeInDifferentRooms(t *testing.T) {
	request := Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 1},
			{ID: 2, FacultyID: "f2", SectionID: 2, RequiredSlots: 1},
			{ID: 3, FacultyID: "f3", SectionID: 3, RequiredSlots: 1},
		},
		// One time, three rooms: only works if parallel classes are allowed.
		Slots: []domain.Slot{slot(1, 9, 1), slot(1, 9, 2), slot(1, 9, 3)},
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatalf("independent sections should run in parallel: %v", err)
	}
	checkTimetable(t, request, result)
}

func TestRequiredSlotsAreAllBookedOnDifferentDays(t *testing.T) {
	request := Request{
		Offerings: []domain.Offering{{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 3}},
		Slots:     CandidateSlots(5, 2, 1),
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	checkTimetable(t, request, result)

	request.Slots = CandidateSlots(2, 4, 2)
	if _, err := Generate(request); !errors.Is(err, ErrNoSolution) {
		t.Fatalf("three sessions on different days cannot fit in two days, got %v", err)
	}
}

func TestSharedFacultyAndSectionAreNeverDoubleBooked(t *testing.T) {
	request := Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 2},
			{ID: 2, FacultyID: "f1", SectionID: 2, RequiredSlots: 2},
			{ID: 3, FacultyID: "f2", SectionID: 1, RequiredSlots: 2},
			{ID: 4, FacultyID: "f3", SectionID: 3, RequiredSlots: 2},
		},
		Slots: CandidateSlots(3, 2, 3),
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	checkTimetable(t, request, result)
}

func TestRoomCapacityAndLabsAreRespected(t *testing.T) {
	request := Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 1, Students: 80},
			{ID: 2, FacultyID: "f2", SectionID: 2, RequiredSlots: 1, Students: 20, NeedsLab: true},
		},
		Slots: []domain.Slot{slot(1, 9, 1), slot(1, 9, 2), slot(1, 9, 3)},
		Rooms: []domain.Room{
			{ID: 1, Capacity: 40},
			{ID: 2, Capacity: 100},
			{ID: 3, Capacity: 30, Laboratory: true},
		},
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	rooms := map[int64]int64{}
	for _, a := range result.Assignments {
		rooms[a.OfferingID] = a.Slot.RoomID
	}
	if rooms[1] != 2 {
		t.Fatalf("80 students need the 100-seat room, got room %d", rooms[1])
	}
	if rooms[2] != 3 {
		t.Fatalf("lab class needs the lab, got room %d", rooms[2])
	}

	request.Rooms[2].Laboratory = false
	if _, err := Generate(request); !errors.Is(err, ErrNoSolution) {
		t.Fatalf("lab class with no lab should fail, got %v", err)
	}
}

func TestFacultyUnavailabilityIsRespected(t *testing.T) {
	request := Request{
		Offerings:   []domain.Offering{{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 1}},
		Slots:       []domain.Slot{slot(1, 9, 1), slot(2, 9, 1)},
		Unavailable: []domain.Unavailability{{FacultyID: "f1", Weekday: 1, Start: 0, End: 24}},
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Assignments[0].Slot.Weekday; got != 2 {
		t.Fatalf("faculty is unavailable on day 1, got day %d", got)
	}

	request.Unavailable = append(request.Unavailable, domain.Unavailability{FacultyID: "f1", Weekday: 2, Start: 9, End: 10})
	if _, err := Generate(request); !errors.Is(err, ErrNoSolution) {
		t.Fatalf("faculty with no free time should fail, got %v", err)
	}
}

func TestRealisticWeekIsSolved(t *testing.T) {
	var offerings []domain.Offering
	id := int64(0)
	for section := int64(1); section <= 4; section++ {
		for course := 0; course < 4; course++ {
			id++
			offerings = append(offerings, domain.Offering{
				ID:            id,
				FacultyID:     []string{"f1", "f2", "f3", "f4", "f5", "f6"}[(int(section)+course)%6],
				SectionID:     section,
				RequiredSlots: 2,
				Students:      40,
			})
		}
	}
	request := Request{
		Offerings: offerings,
		Slots:     CandidateSlots(5, 4, 3),
		Rooms:     []domain.Room{{ID: 1, Capacity: 60}, {ID: 2, Capacity: 60}, {ID: 3, Capacity: 60}},
	}
	result, err := Generate(request)
	if err != nil {
		t.Fatalf("16 offerings x 2 sessions should fit in 60 room-slots: %v", err)
	}
	checkTimetable(t, request, result)
}

func TestSearchStopsWhenContextEnds(t *testing.T) {
	// 12 classes for one section but only 11 distinct times: impossible, and
	// the search has to try a huge number of orderings to find that out.
	var offerings []domain.Offering
	for i := int64(1); i <= 12; i++ {
		offerings = append(offerings, domain.Offering{ID: i, FacultyID: "f" + string(rune('a'+i)), SectionID: 1, RequiredSlots: 1})
	}
	request := Request{Offerings: offerings, Slots: CandidateSlots(1, 11, 1)}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := GenerateContext(ctx, request)
	if !errors.Is(err, ErrStopped) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a stopped search, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("search took %v to notice the deadline", elapsed)
	}
}
