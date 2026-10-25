package solver

import (
	"errors"
	"sort"
	"campusflow/services/scheduler/domain"
)

var ErrNoSolution = errors.New("no feasible timetable solution")

type Request struct { Offerings []domain.Offering; Slots []domain.Slot }
type Assignment struct { OfferingID int64; Slot domain.Slot }
type Result struct { Assignments []Assignment; Score int }

func Generate(request Request) (Result, error) {
	if len(request.Offerings) == 0 { return Result{}, nil }
	ordered := append([]domain.Offering(nil), request.Offerings...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].RequiredSlots > ordered[j].RequiredSlots })
	used := make([]domain.Slot, 0, len(ordered))
	assignments := make([]Assignment, 0, len(ordered))
	if !search(ordered, request.Slots, 0, used, &assignments) { return Result{}, ErrNoSolution }
	return Result{Assignments: assignments, Score: score(assignments)}, nil
}

func search(offerings []domain.Offering, slots []domain.Slot, index int, used []domain.Slot, result *[]Assignment) bool {
	if index == len(offerings) { return true }
	offering := offerings[index]
	for _, candidate := range slots {
		if !validForOffering(candidate, offering, used) { continue }
		*result = append(*result, Assignment{OfferingID: offering.ID, Slot: candidate})
		if search(offerings, slots, index+1, append(used, candidate), result) { return true }
		*result = (*result)[:len(*result)-1]
	}
	return false
}

func validForOffering(candidate domain.Slot, offering domain.Offering, used []domain.Slot) bool {
	if candidate.Start < 0 || candidate.End <= candidate.Start { return false }
	if offering.RequiredSlots <= 0 { return false }
	return Valid(candidate, used)
}

func Valid(candidate domain.Slot, occupied []domain.Slot) bool {
	for _, existing := range occupied {
		if domain.Overlaps(candidate, existing) { return false }
	}
	return true
}

func score(assignments []Assignment) int {
	if len(assignments) < 2 { return 0 }
	byDay := map[int]int{}
	for _, assignment := range assignments { byDay[assignment.Slot.Weekday]++ }
	penalty := 0
	for _, count := range byDay { if count > 3 { penalty += count - 3 } }
	return penalty
}

func CandidateSlots(days, periods, rooms int) []domain.Slot {
	if days < 1 || periods < 1 || rooms < 1 { return nil }
	result := make([]domain.Slot, 0, days*periods*rooms)
	for day := 1; day <= days; day++ {
		for period := 0; period < periods; period++ {
			for room := 1; room <= rooms; room++ {
				result = append(result, domain.Slot{Weekday: day, Start: period, End: period + 1, RoomID: int64(room)})
			}
		}
	}
	return result
}

func SameFacultyConflict(a, b domain.Offering) bool { return a.FacultyID != "" && a.FacultyID == b.FacultyID }
func SameSectionConflict(a, b domain.Offering) bool { return a.SectionID != 0 && a.SectionID == b.SectionID }

func Compatible(a, b domain.Offering) bool { return !SameFacultyConflict(a, b) && !SameSectionConflict(a, b) }

func FilterCompatible(source domain.Offering, candidates []domain.Offering) []domain.Offering {
	result := make([]domain.Offering, 0, len(candidates))
	for _, candidate := range candidates { if Compatible(source, candidate) { result = append(result, candidate) } }
	return result
}

func NormalizeSlots(slots []domain.Slot) []domain.Slot {
	result := append([]domain.Slot(nil), slots...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Weekday != result[j].Weekday { return result[i].Weekday < result[j].Weekday }
		if result[i].Start != result[j].Start { return result[i].Start < result[j].Start }
		return result[i].RoomID < result[j].RoomID
	})
	return result
}

func IsRoomCapacitySufficient(capacity, students int) bool { return capacity > 0 && students > 0 && capacity >= students }
func IsLaboratoryCompatible(required, laboratory bool) bool { return !required || laboratory }
func IsWeekdayValid(day int) bool { return day >= 1 && day <= 7 }
func IsTimeRangeValid(start, end int) bool { return start >= 0 && end > start }

func ValidateSlot(slot domain.Slot) error {
	if !IsWeekdayValid(slot.Weekday) { return errors.New("weekday is outside the academic week") }
	if !IsTimeRangeValid(slot.Start, slot.End) { return errors.New("slot has an invalid time range") }
	if slot.RoomID <= 0 { return errors.New("slot requires a room") }
	return nil
}

func ValidateRequest(request Request) error {
	if len(request.Offerings) == 0 { return errors.New("at least one offering is required") }
	if len(request.Slots) == 0 { return errors.New("at least one slot is required") }
	for _, slot := range request.Slots { if err := ValidateSlot(slot); err != nil { return err } }
	for _, offering := range request.Offerings { if offering.ID <= 0 || offering.RequiredSlots <= 0 { return errors.New("offering has invalid identity or requirements") } }
	return nil
}

func GenerateValidated(request Request) (Result, error) {
	if err := ValidateRequest(request); err != nil { return Result{}, err }
	return Generate(request)
}

func RoomConflict(a, b domain.Slot) bool { return a.RoomID == b.RoomID && domain.Overlaps(a, b) }
func AnyRoomConflict(candidate domain.Slot, occupied []domain.Slot) bool {
	for _, slot := range occupied { if RoomConflict(candidate, slot) { return true } }
	return false
}

func FacultyConflict(candidate domain.Slot, faculty string, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	for _, assignment := range assignments {
		if domain.Overlaps(candidate, assignment.Slot) && offerings[assignment.OfferingID].FacultyID == faculty { return true }
	}
	return false
}

func SectionConflict(candidate domain.Slot, section int64, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	for _, assignment := range assignments {
		if domain.Overlaps(candidate, assignment.Slot) && offerings[assignment.OfferingID].SectionID == section { return true }
	}
	return false
}

func Feasible(candidate domain.Slot, offering domain.Offering, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	if !Valid(candidate, slotsOf(assignments)) { return false }
	if FacultyConflict(candidate, offering.FacultyID, assignments, offerings) { return false }
	return !SectionConflict(candidate, offering.SectionID, assignments, offerings)
}

func slotsOf(assignments []Assignment) []domain.Slot {
	result := make([]domain.Slot, 0, len(assignments))
	for _, assignment := range assignments { result = append(result, assignment.Slot) }
	return result
}
