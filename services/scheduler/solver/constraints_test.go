package solver

import (
	"campusflow/services/scheduler/domain"
	"testing"
)

func TestRoomCapacityBoundaries(t *testing.T) {
	cases := []struct {
		capacity, students int
		valid              bool
	}{
		{1, 1, true}, {10, 10, true}, {11, 10, true}, {9, 10, false}, {0, 1, false}, {10, 0, false},
	}
	for _, tc := range cases {
		if got := IsRoomCapacitySufficient(tc.capacity, tc.students); got != tc.valid {
			t.Fatalf("capacity=%d students=%d got=%v", tc.capacity, tc.students, got)
		}
	}
}

func TestLaboratoryBoundaries(t *testing.T) {
	cases := []struct{ required, laboratory, valid bool }{{false, false, true}, {false, true, true}, {true, true, true}, {true, false, false}}
	for _, tc := range cases {
		if got := IsLaboratoryCompatible(tc.required, tc.laboratory); got != tc.valid {
			t.Fatalf("required=%v laboratory=%v got=%v", tc.required, tc.laboratory, got)
		}
	}
}

func TestSlotOverlapMatrix(t *testing.T) {
	base := domain.Slot{Weekday: 1, Start: 9, End: 11, RoomID: 1}
	cases := []struct {
		candidate domain.Slot
		overlap   bool
	}{
		{domain.Slot{Weekday: 1, Start: 8, End: 9, RoomID: 1}, false},
		{domain.Slot{Weekday: 1, Start: 11, End: 12, RoomID: 1}, false},
		{domain.Slot{Weekday: 1, Start: 8, End: 10, RoomID: 1}, true},
		{domain.Slot{Weekday: 1, Start: 10, End: 12, RoomID: 1}, true},
		{domain.Slot{Weekday: 2, Start: 9, End: 11, RoomID: 1}, false},
	}
	for _, tc := range cases {
		if got := domain.Overlaps(base, tc.candidate); got != tc.overlap {
			t.Fatalf("candidate=%+v got=%v", tc.candidate, got)
		}
	}
}

func TestNormalizedCopyDoesNotMutateInput(t *testing.T) {
	input := []domain.Slot{{Weekday: 2, Start: 9, End: 10, RoomID: 1}, {Weekday: 1, Start: 9, End: 10, RoomID: 1}}
	_ = NormalizeSlots(input)
	if input[0].Weekday != 2 {
		t.Fatal("normalization mutated input")
	}
}

func TestFilterCompatible(t *testing.T) {
	source := domain.Offering{FacultyID: "f1", SectionID: 1}
	candidates := []domain.Offering{{ID: 1, FacultyID: "f1", SectionID: 2}, {ID: 2, FacultyID: "f2", SectionID: 1}, {ID: 3, FacultyID: "f2", SectionID: 2}}
	result := FilterCompatible(source, candidates)
	if len(result) != 1 || result[0].ID != 3 {
		t.Fatalf("unexpected compatible offerings: %+v", result)
	}
}

func TestGenerateValidatedRejectsInvalidSlot(t *testing.T) {
	request := Request{Offerings: []domain.Offering{{ID: 1, RequiredSlots: 1}}, Slots: []domain.Slot{{Weekday: 9, Start: 8, End: 9, RoomID: 1}}}
	if _, err := GenerateValidated(request); err == nil {
		t.Fatal("invalid weekday should be rejected before solving")
	}
}

func TestGenerateKeepsOfferingIdentity(t *testing.T) {
	request := Request{Offerings: []domain.Offering{{ID: 99, RequiredSlots: 1}}, Slots: []domain.Slot{{Weekday: 5, Start: 13, End: 14, RoomID: 8}}}
	result, err := GenerateValidated(request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Assignments[0].OfferingID != 99 {
		t.Fatal("offering identity was not preserved")
	}
}
