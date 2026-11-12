package solver

import (
	"testing"

	"campusflow/services/scheduler/domain"
)

// sustRequest mirrors a small SUST term: three sections of 60, 55 and 50
// students, a 70-seat room, a 40-seat lab and a 60-seat room, Sunday to
// Thursday with four periods. Before rooms were scored, every session landed
// in the first room on the first two days.
func sustRequest() Request {
	rooms := []domain.Room{{ID: 1, Capacity: 70}, {ID: 2, Capacity: 40, Laboratory: true}, {ID: 3, Capacity: 60}}
	periods := [][2]int{{540, 600}, {600, 660}, {675, 735}, {840, 900}}
	var slots []domain.Slot
	for _, room := range rooms {
		for _, day := range []int{7, 1, 2, 3, 4} {
			for _, period := range periods {
				slots = append(slots, domain.Slot{Weekday: day, Start: period[0], End: period[1], RoomID: room.ID})
			}
		}
	}
	return Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "rahim", SectionID: 1, RequiredSlots: 2, Students: 60},
			{ID: 2, FacultyID: "rahim", SectionID: 2, RequiredSlots: 2, Students: 55},
			{ID: 3, FacultyID: "nusrat", SectionID: 3, RequiredSlots: 2, Students: 50},
		},
		Slots: slots,
		Rooms: rooms,
	}
}

func TestGenerateUsesBestFittingRoomsAndSpreadsDays(t *testing.T) {
	request := sustRequest()
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Assignments) != 6 {
		t.Fatalf("expected 6 sessions, got %d", len(result.Assignments))
	}
	type roomDay struct {
		room int64
		day  int
	}
	load := map[roomDay]int{}
	for _, assignment := range result.Assignments {
		if assignment.Slot.RoomID == 2 {
			t.Errorf("offering %d was put in the lab although it needs none", assignment.OfferingID)
		}
		// Every section fits the 60-seat room, which wastes fewer seats than the 70-seat one.
		if assignment.Slot.RoomID != 3 {
			t.Errorf("offering %d got room %d, want the best-fitting room 3", assignment.OfferingID, assignment.Slot.RoomID)
		}
		load[roomDay{assignment.Slot.RoomID, assignment.Slot.Weekday}]++
	}
	for key, count := range load {
		if count > roomsPerDayBeforePenalty {
			t.Errorf("room %d holds %d sessions on day %d", key.room, count, key.day)
		}
	}
	if result.Score != 2 {
		t.Errorf("score = %d, want 2 (each of the 50-student section's two sessions leaves 10 seats empty)", result.Score)
	}
}

func TestGenerateMovesToAnotherRoomWhenOneIsFull(t *testing.T) {
	request := sustRequest()
	// Only Sunday and Monday: six sessions cannot all fit in room 3 without
	// crowding it, so some move to the 70-seat room.
	var slots []domain.Slot
	for _, slot := range request.Slots {
		if slot.Weekday == 7 || slot.Weekday == 1 {
			slots = append(slots, slot)
		}
	}
	request.Slots = slots
	result, err := Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	used := map[int64]int{}
	for _, assignment := range result.Assignments {
		used[assignment.Slot.RoomID]++
	}
	if used[1] == 0 || used[3] == 0 || used[2] != 0 {
		t.Fatalf("rooms used = %v, want both lecture rooms and not the lab", used)
	}
	if want := scoreWithPreferences(result.Assignments, request.offeringMap(), nil) + roomPenalty(result.Assignments, request.offeringMap(), request.roomMap()); result.Score != want {
		t.Fatalf("reported score %d differs from recomputed %d", result.Score, want)
	}
}

func TestRoomPenaltyCountsWasteLabsAndCrowding(t *testing.T) {
	offerings := map[int64]domain.Offering{1: {ID: 1, Students: 30}, 2: {ID: 2, Students: 30, NeedsLab: true}}
	rooms := map[int64]domain.Room{1: {ID: 1, Capacity: 70}, 2: {ID: 2, Capacity: 30, Laboratory: true}}
	assignments := []Assignment{
		{OfferingID: 1, Slot: domain.Slot{Weekday: 1, Start: 0, End: 1, RoomID: 1}}, // 40 empty seats: 4
		{OfferingID: 1, Slot: domain.Slot{Weekday: 2, Start: 0, End: 1, RoomID: 2}}, // theory in lab: 3
		{OfferingID: 2, Slot: domain.Slot{Weekday: 3, Start: 0, End: 1, RoomID: 2}}, // lab class in lab: 0
	}
	if got := roomPenalty(assignments, offerings, rooms); got != 7 {
		t.Fatalf("penalty = %d, want 7", got)
	}
	crowded := []Assignment{
		{OfferingID: 2, Slot: domain.Slot{Weekday: 1, Start: 0, End: 1, RoomID: 2}},
		{OfferingID: 2, Slot: domain.Slot{Weekday: 1, Start: 1, End: 2, RoomID: 2}},
		{OfferingID: 2, Slot: domain.Slot{Weekday: 1, Start: 2, End: 3, RoomID: 2}},
	}
	if got := roomPenalty(crowded, offerings, rooms); got != 1 {
		t.Fatalf("crowding penalty = %d, want 1", got)
	}
	// With a single room there is nowhere to spread to, so crowding is free.
	if got := roomPenalty(crowded, offerings, map[int64]domain.Room{2: rooms[2]}); got != 0 {
		t.Fatalf("single-room crowding penalty = %d, want 0", got)
	}
}

func (r Request) offeringMap() map[int64]domain.Offering { return newProblem(r).offerings }
func (r Request) roomMap() map[int64]domain.Room         { return newProblem(r).rooms }
