package solver

import (
	"campusflow/services/scheduler/domain"
	"testing"
)

func slot(day, start, room int) domain.Slot {
	return domain.Slot{Weekday: day, Start: start, End: start + 1, RoomID: int64(room)}
}

func TestOverlappingSlotsAreRejected(t *testing.T) {
	occupied := []domain.Slot{slot(1, 9, 1)}
	if Valid(slot(1, 9, 2), occupied) {
		t.Fatal("overlapping faculty time should be rejected")
	}
	if Valid(slot(1, 10, 2), occupied) == false {
		t.Fatal("adjacent slot should be accepted")
	}
}

func TestDifferentDaysAreCompatible(t *testing.T) {
	if !Valid(slot(2, 9, 1), []domain.Slot{slot(1, 9, 1)}) {
		t.Fatal("different days should be compatible")
	}
}

func TestCandidateSlotGeneration(t *testing.T) {
	slots := CandidateSlots(5, 6, 3)
	if len(slots) != 90 {
		t.Fatalf("expected 90 slots, got %d", len(slots))
	}
	if slots[0] != slot(1, 0, 1) {
		t.Fatalf("unexpected first slot: %+v", slots[0])
	}
}

func TestCandidateSlotGenerationRejectsInvalidDimensions(t *testing.T) {
	for _, input := range [][3]int{{0, 1, 1}, {1, 0, 1}, {1, 1, 0}, {-1, 2, 2}} {
		if CandidateSlots(input[0], input[1], input[2]) != nil {
			t.Fatalf("expected nil for %+v", input)
		}
	}
}

func TestCapacityAndLaboratoryRules(t *testing.T) {
	if !IsRoomCapacitySufficient(40, 40) {
		t.Fatal("equal capacity should pass")
	}
	if IsRoomCapacitySufficient(39, 40) {
		t.Fatal("insufficient capacity should fail")
	}
	if !IsLaboratoryCompatible(false, false) {
		t.Fatal("lecture can use a normal room")
	}
	if IsLaboratoryCompatible(true, false) {
		t.Fatal("lab course needs a laboratory")
	}
}

func TestSlotValidation(t *testing.T) {
	valid := slot(3, 8, 2)
	if err := ValidateSlot(valid); err != nil {
		t.Fatal(err)
	}
	cases := []domain.Slot{
		{Weekday: 0, Start: 8, End: 9, RoomID: 1},
		{Weekday: 8, Start: 8, End: 9, RoomID: 1},
		{Weekday: 1, Start: 9, End: 9, RoomID: 1},
		{Weekday: 1, Start: 10, End: 9, RoomID: 1},
		{Weekday: 1, Start: 8, End: 9, RoomID: 0},
	}
	for _, candidate := range cases {
		if ValidateSlot(candidate) == nil {
			t.Fatalf("expected invalid slot: %+v", candidate)
		}
	}
}

func TestGenerateProducesAssignment(t *testing.T) {
	request := Request{Offerings: []domain.Offering{{ID: 1, FacultyID: "faculty-1", SectionID: 1, RequiredSlots: 1}}, Slots: []domain.Slot{slot(1, 8, 1)}}
	result, err := GenerateValidated(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Assignments) != 1 {
		t.Fatalf("expected one assignment, got %d", len(result.Assignments))
	}
	if result.Assignments[0].OfferingID != 1 {
		t.Fatal("assignment belongs to wrong offering")
	}
}

func TestGenerateDetectsImpossibleRequests(t *testing.T) {
	offerings := []domain.Offering{{ID: 1, FacultyID: "same", SectionID: 1, RequiredSlots: 1}, {ID: 2, FacultyID: "same", SectionID: 2, RequiredSlots: 1}}
	request := Request{Offerings: offerings, Slots: []domain.Slot{slot(1, 8, 1), slot(2, 8, 1)}}
	if _, err := Generate(request); err != nil {
		t.Fatal("basic solver should find a distinct room/day when available")
	}
	request.Slots = []domain.Slot{slot(1, 8, 1)}
	result, err := Generate(request)
	if err == nil {
		t.Fatal("two offerings cannot share a single slot")
	}
	if result.Assignments != nil {
		t.Fatal("failed generation should not return partial assignments")
	}
}

func TestOfferingCompatibility(t *testing.T) {
	base := domain.Offering{ID: 1, FacultyID: "faculty-1", SectionID: 1, RequiredSlots: 1}
	if Compatible(base, domain.Offering{ID: 2, FacultyID: "faculty-1", SectionID: 2, RequiredSlots: 1}) {
		t.Fatal("same faculty conflicts")
	}
	if Compatible(base, domain.Offering{ID: 2, FacultyID: "faculty-2", SectionID: 1, RequiredSlots: 1}) {
		t.Fatal("same section conflicts")
	}
	if !Compatible(base, domain.Offering{ID: 2, FacultyID: "faculty-2", SectionID: 2, RequiredSlots: 1}) {
		t.Fatal("independent offerings should be compatible")
	}
}

func TestNormalizeSlots(t *testing.T) {
	input := []domain.Slot{slot(2, 9, 2), slot(1, 10, 1), slot(1, 8, 3), slot(1, 8, 1)}
	result := NormalizeSlots(input)
	want := []domain.Slot{slot(1, 8, 1), slot(1, 8, 3), slot(1, 10, 1), slot(2, 9, 2)}
	for i := range want {
		if result[i] != want[i] {
			t.Fatalf("position %d: got %+v want %+v", i, result[i], want[i])
		}
	}
}

func TestRoomConflict(t *testing.T) {
	if !RoomConflict(slot(1, 8, 1), slot(1, 8, 1)) {
		t.Fatal("same room and time must conflict")
	}
	if RoomConflict(slot(1, 8, 1), slot(1, 8, 2)) {
		t.Fatal("different rooms should not conflict")
	}
	if RoomConflict(slot(1, 8, 1), slot(1, 9, 1)) {
		t.Fatal("adjacent room reservations should not conflict")
	}
}

func TestAnyRoomConflict(t *testing.T) {
	occupied := []domain.Slot{slot(1, 8, 1), slot(2, 8, 2)}
	if !AnyRoomConflict(slot(1, 8, 1), occupied) {
		t.Fatal("expected room conflict")
	}
	if AnyRoomConflict(slot(1, 9, 1), occupied) {
		t.Fatal("unexpected room conflict")
	}
}

func TestFacultyAndSectionConflicts(t *testing.T) {
	offerings := map[int64]domain.Offering{1: {ID: 1, FacultyID: "f1", SectionID: 10}, 2: {ID: 2, FacultyID: "f2", SectionID: 20}}
	assignments := []Assignment{{OfferingID: 1, Slot: slot(1, 8, 1)}}
	if !FacultyConflict(slot(1, 8, 2), "f1", assignments, offerings) {
		t.Fatal("faculty conflict not detected")
	}
	if FacultyConflict(slot(1, 8, 2), "f2", assignments, offerings) {
		t.Fatal("unexpected faculty conflict")
	}
	if !SectionConflict(slot(1, 8, 2), 10, assignments, offerings) {
		t.Fatal("section conflict not detected")
	}
	if SectionConflict(slot(1, 8, 2), 20, assignments, offerings) {
		t.Fatal("unexpected section conflict")
	}
}

func TestFeasibleCandidate(t *testing.T) {
	offerings := map[int64]domain.Offering{1: {ID: 1, FacultyID: "f1", SectionID: 10}}
	assignments := []Assignment{{OfferingID: 1, Slot: slot(1, 8, 1)}}
	if Feasible(slot(1, 9, 2), offerings[1], assignments, offerings) == false {
		t.Fatal("adjacent candidate should be feasible")
	}
	if Feasible(slot(1, 8, 2), offerings[1], assignments, offerings) {
		t.Fatal("overlapping candidate should be infeasible")
	}
}

func TestValidateRequest(t *testing.T) {
	valid := Request{Offerings: []domain.Offering{{ID: 1, RequiredSlots: 1}}, Slots: []domain.Slot{slot(1, 8, 1)}}
	if err := ValidateRequest(valid); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRequest(Request{}); err == nil {
		t.Fatal("empty request should fail")
	}
	if err := ValidateRequest(Request{Offerings: valid.Offerings}); err == nil {
		t.Fatal("missing slots should fail")
	}
	if err := ValidateRequest(Request{Offerings: []domain.Offering{{ID: 0, RequiredSlots: 1}}, Slots: valid.Slots}); err == nil {
		t.Fatal("invalid offering should fail")
	}
	if err := ValidateRequest(Request{Offerings: []domain.Offering{{ID: 1, RequiredSlots: 0}}, Slots: valid.Slots}); err == nil {
		t.Fatal("invalid requirement should fail")
	}
}

func TestScorePenalizesDenseDays(t *testing.T) {
	assignments := []Assignment{{Slot: slot(1, 1, 1)}, {Slot: slot(1, 2, 1)}, {Slot: slot(1, 3, 1)}, {Slot: slot(1, 4, 1)}}
	if score(assignments) != 1 {
		t.Fatalf("expected one density penalty, got %d", score(assignments))
	}
}

func TestScoreHonorsFacultyPreferences(t *testing.T) {
	offerings := map[int64]domain.Offering{1: {ID: 1, FacultyID: "faculty-1"}}
	assignments := []Assignment{{OfferingID: 1, Slot: slot(2, 8, 1)}}
	preferences := []domain.Preference{{FacultyID: "faculty-1", PreferredWeekdays: []int{1}, PreferredStart: 9, PreferredEnd: 11, Weight: 3}}
	if scoreWithPreferences(assignments, offerings, preferences) != 6 {
		t.Fatalf("expected day and time penalties")
	}
}

func TestGenerateReturnsPreferenceScore(t *testing.T) {
	request := Request{Offerings: []domain.Offering{{ID: 1, FacultyID: "f", RequiredSlots: 1}}, Slots: []domain.Slot{slot(1, 8, 1), slot(2, 10, 1)}, Preferences: []domain.Preference{{FacultyID: "f", PreferredWeekdays: []int{2}, PreferredStart: 10, PreferredEnd: 11}}}
	result, err := GenerateValidated(request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Score != 0 || result.Assignments[0].Slot.Weekday != 2 {
		t.Fatalf("preference was not optimized: %+v", result)
	}
}

func TestWeekdayAndTimeBoundaries(t *testing.T) {
	for day := 1; day <= 7; day++ {
		if !IsWeekdayValid(day) {
			t.Fatalf("day %d should be valid", day)
		}
	}
	if IsWeekdayValid(0) || IsWeekdayValid(8) {
		t.Fatal("invalid weekdays accepted")
	}
	if !IsTimeRangeValid(0, 1) || IsTimeRangeValid(4, 4) || IsTimeRangeValid(5, 3) {
		t.Fatal("time range boundary is wrong")
	}
}

func TestEmptyGeneration(t *testing.T) {
	result, err := Generate(Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Assignments) != 0 || result.Score != 0 {
		t.Fatalf("unexpected empty result: %+v", result)
	}
}
