package solver

import (
	"errors"
	"fmt"

	"campusflow/services/scheduler/domain"
)

// ErrBadMove is wrapped by every reason CheckMove refuses a manual change.
var ErrBadMove = errors.New("the session cannot move there")

// CheckMove reports whether the session at index may move to slot without
// breaking a hard rule of the request: a known room, big enough and a lab
// when needed, a time the teacher is available, a day without another of the
// offering's sessions, and no room, teacher or section clash.
func CheckMove(request Request, assignments []Assignment, index int, slot domain.Slot) error {
	if index < 0 || index >= len(assignments) {
		return fmt.Errorf("%w: there is no session %d", ErrBadMove, index)
	}
	if err := ValidateSlot(slot); err != nil {
		return fmt.Errorf("%w: %v", ErrBadMove, err)
	}
	p := newProblem(request)
	offering, ok := p.offerings[assignments[index].OfferingID]
	if !ok {
		return fmt.Errorf("%w: the session's offering is not in the request", ErrBadMove)
	}
	room, known := p.rooms[slot.RoomID]
	switch {
	case len(p.rooms) > 0 && !known:
		return fmt.Errorf("%w: room %d was not available to this timetable", ErrBadMove, slot.RoomID)
	case known && !IsLaboratoryCompatible(offering.NeedsLab, room.Laboratory):
		return fmt.Errorf("%w: the class needs a laboratory", ErrBadMove)
	case known && offering.Students > 0 && !IsRoomCapacitySufficient(room.Capacity, offering.Students):
		return fmt.Errorf("%w: the room seats %d, the section has %d students", ErrBadMove, room.Capacity, offering.Students)
	}
	for _, blocked := range p.unavailable[offering.FacultyID] {
		if offering.FacultyID != "" && blocked.Blocks(slot) {
			return fmt.Errorf("%w: the teacher is not available then", ErrBadMove)
		}
	}
	others := make([]Assignment, 0, len(assignments)-1)
	others = append(others, assignments[:index]...)
	others = append(others, assignments[index+1:]...)
	for _, other := range others {
		if other.OfferingID == offering.ID && other.Slot.Weekday == slot.Weekday {
			return fmt.Errorf("%w: the offering already has a session that day", ErrBadMove)
		}
	}
	switch {
	case AnyRoomConflict(slot, slotsOf(others)):
		return fmt.Errorf("%w: the room is taken then", ErrBadMove)
	case offering.FacultyID != "" && FacultyConflict(slot, offering.FacultyID, others, p.offerings):
		return fmt.Errorf("%w: the teacher has another class then", ErrBadMove)
	case offering.SectionID != 0 && SectionConflict(slot, offering.SectionID, others, p.offerings):
		return fmt.Errorf("%w: the section has another class then", ErrBadMove)
	}
	return nil
}

// Score is the penalty of a complete timetable for the request, as Generate
// reports it.
func Score(request Request, assignments []Assignment) int {
	p := newProblem(request)
	return p.total(assignments, request.Preferences)
}
