package solver

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"campusflow/services/scheduler/domain"
)

var ErrNoSolution = errors.New("no feasible timetable solution")

// ErrStopped wraps the context error when a search is cancelled or times out.
var ErrStopped = errors.New("timetable search stopped")

// checkEvery is how many search steps run between context checks.
const checkEvery = 1024
const maxOptimizationSteps = 100000

type Request struct {
	Offerings []domain.Offering `json:"offerings"`
	Slots     []domain.Slot     `json:"slots"`
	// Rooms is optional. A slot whose room is listed must fit the offering's
	// size and lab needs; rooms not listed are not checked.
	Rooms []domain.Room `json:"rooms,omitempty"`
	// Unavailable lists times faculty cannot teach.
	Unavailable []domain.Unavailability `json:"unavailable,omitempty"`
	Preferences []domain.Preference     `json:"preferences,omitempty"`
	// Limits caps faculty members' weekly sessions. Every offering gets all
	// its sessions, so a request that gives someone more than their limit
	// has no solution and is refused before the search.
	Limits []domain.Workload `json:"limits,omitempty"`
}
type Assignment struct {
	OfferingID int64       `json:"offering_id"`
	Slot       domain.Slot `json:"slot"`
}
type Result struct {
	Assignments []Assignment `json:"assignments"`
	Score       int          `json:"score"`
}

// problem holds the lookups shared by one search.
type problem struct {
	ctx         context.Context
	steps       int
	stopped     error
	offerings   map[int64]domain.Offering
	rooms       map[int64]domain.Room
	unavailable map[string][]domain.Unavailability
}

func newProblem(request Request) problem {
	p := problem{
		offerings:   make(map[int64]domain.Offering, len(request.Offerings)),
		rooms:       make(map[int64]domain.Room, len(request.Rooms)),
		unavailable: map[string][]domain.Unavailability{},
	}
	for _, offering := range request.Offerings {
		p.offerings[offering.ID] = offering
	}
	for _, room := range request.Rooms {
		p.rooms[room.ID] = room
	}
	for _, item := range request.Unavailable {
		p.unavailable[item.FacultyID] = append(p.unavailable[item.FacultyID], item)
	}
	return p
}

// fits checks the rules that do not depend on other assignments.
func (p problem) fits(candidate domain.Slot, offering domain.Offering) bool {
	if !IsTimeRangeValid(candidate.Start, candidate.End) || offering.RequiredSlots <= 0 {
		return false
	}
	if room, ok := p.rooms[candidate.RoomID]; ok {
		if !IsLaboratoryCompatible(offering.NeedsLab, room.Laboratory) {
			return false
		}
		if offering.Students > 0 && !IsRoomCapacitySufficient(room.Capacity, offering.Students) {
			return false
		}
	}
	for _, blocked := range p.unavailable[offering.FacultyID] {
		if offering.FacultyID != "" && blocked.Blocks(candidate) {
			return false
		}
	}
	return true
}

// allowed checks a candidate against the fixed rules and every assignment so far.
func (p problem) allowed(candidate domain.Slot, offering domain.Offering, assignments []Assignment) bool {
	if !p.fits(candidate, offering) {
		return false
	}
	for _, assignment := range assignments {
		// Sessions of the same offering go on different days.
		if assignment.OfferingID == offering.ID && assignment.Slot.Weekday == candidate.Weekday {
			return false
		}
	}
	return Feasible(candidate, offering, assignments, p.offerings)
}

// Generate assigns every offering its RequiredSlots sessions so that no room,
// faculty member or section is double-booked. It returns ErrNoSolution when
// no such timetable exists for the given slots.
func Generate(request Request) (Result, error) {
	return GenerateContext(context.Background(), request)
}

// GenerateContext is Generate that stops with ErrStopped when ctx is done.
func GenerateContext(ctx context.Context, request Request) (Result, error) {
	if len(request.Offerings) == 0 {
		return Result{}, nil
	}
	p := newProblem(request)
	p.ctx = ctx

	// Book the hardest offerings first: fewest usable slots per required session.
	options := make(map[int64]int, len(request.Offerings))
	for _, offering := range request.Offerings {
		for _, candidate := range request.Slots {
			if p.fits(candidate, offering) {
				options[offering.ID]++
			}
		}
	}
	ordered := append([]domain.Offering(nil), request.Offerings...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		return options[a.ID]*max(b.RequiredSlots, 1) < options[b.ID]*max(a.RequiredSlots, 1)
	})

	sessions := make([]domain.Offering, 0, len(ordered))
	for _, offering := range ordered {
		if offering.RequiredSlots <= 0 || options[offering.ID] < offering.RequiredSlots {
			return Result{}, ErrNoSolution
		}
		for i := 0; i < offering.RequiredSlots; i++ {
			sessions = append(sessions, offering)
		}
	}

	assignments := make([]Assignment, 0, len(sessions))
	best := make([]Assignment, 0, len(sessions))
	bestScore := int(^uint(0) >> 1)
	found := p.searchBest(sessions, request.Slots, &assignments, &best, &bestScore, request.Preferences)
	if p.stopped != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrStopped, p.stopped)
	}
	if !found {
		return Result{}, ErrNoSolution
	}
	return Result{Assignments: best, Score: bestScore}, nil
}

// searchBest enumerates feasible solutions and retains the lowest-penalty one.
// Hard constraints are still checked before this function evaluates any soft
// preference, so preferences can never make an invalid timetable acceptable.
func (p *problem) searchBest(sessions []domain.Offering, slots []domain.Slot, current, best *[]Assignment, bestScore *int, preferences []domain.Preference) bool {
	p.steps++
	if p.steps > maxOptimizationSteps {
		return false
	}
	if p.steps%checkEvery == 0 && p.ctx != nil {
		if err := p.ctx.Err(); err != nil {
			p.stopped = err
			return false
		}
	}
	if len(*current) == len(sessions) {
		candidateScore := scoreWithPreferences(*current, p.offerings, preferences) + roomPenalty(*current, p.offerings, p.rooms)
		if candidateScore < *bestScore {
			*bestScore = candidateScore
			*best = append((*best)[:0], (*current)...)
		}
		return true
	}
	found := false
	offering := sessions[len(*current)]
	for _, candidate := range p.ranked(slots, offering, *current) {
		*current = append(*current, Assignment{OfferingID: offering.ID, Slot: candidate})
		if p.searchBest(sessions, slots, current, best, bestScore, preferences) {
			found = true
		}
		*current = (*current)[:len(*current)-1]
		if p.stopped != nil {
			return false
		}
	}
	return found
}

// ranked returns the slots the offering may take next, cheapest first, so the
// first complete timetable the search finds is already a good one and the
// step budget is spent near it. Ties keep the request's slot order, which
// keeps the result deterministic.
func (p *problem) ranked(slots []domain.Slot, offering domain.Offering, current []Assignment) []domain.Slot {
	type option struct {
		slot domain.Slot
		cost int
	}
	options := make([]option, 0, len(slots))
	for _, candidate := range slots {
		if p.allowed(candidate, offering, current) {
			options = append(options, option{candidate, p.estimate(candidate, offering, current)})
		}
	}
	sort.SliceStable(options, func(i, j int) bool { return options[i].cost < options[j].cost })
	result := make([]domain.Slot, len(options))
	for i, item := range options {
		result[i] = item.slot
	}
	return result
}

// estimate is the extra penalty a candidate is likely to add: seats left
// empty, a room already busy that day, and a section or teacher already
// teaching that day. It only orders the search; roomPenalty and
// scoreWithPreferences give the exact score.
func (p *problem) estimate(candidate domain.Slot, offering domain.Offering, current []Assignment) int {
	cost := wastedSeats(p.rooms[candidate.RoomID], offering)
	for _, assignment := range current {
		if assignment.Slot.Weekday != candidate.Weekday {
			continue
		}
		other := p.offerings[assignment.OfferingID]
		if assignment.Slot.RoomID == candidate.RoomID {
			cost += 2
		}
		if offering.SectionID != 0 && other.SectionID == offering.SectionID {
			cost++
		}
		if offering.FacultyID != "" && other.FacultyID == offering.FacultyID {
			cost++
		}
	}
	return cost
}

// seatsPerPoint is how many empty seats cost one penalty point.
const seatsPerPoint = 10

// roomsPerDayBeforePenalty is how many sessions a room holds in a day before
// each further one costs a point.
const roomsPerDayBeforePenalty = 2

// labForTheory is the cost of a class that needs no lab taking a laboratory,
// which labs then lack for the classes that do need one.
const labForTheory = 3

// wastedSeats is one point per seatsPerPoint empty seats when the offering's
// size and the room's capacity are both known, plus labForTheory when a class
// that needs no lab sits in a laboratory.
func wastedSeats(room domain.Room, offering domain.Offering) int {
	cost := 0
	if room.Laboratory && !offering.NeedsLab {
		cost += labForTheory
	}
	if room.Capacity <= 0 || offering.Students <= 0 || room.Capacity < offering.Students {
		return cost
	}
	return cost + (room.Capacity-offering.Students)/seatsPerPoint
}

// roomPenalty scores how rooms are used: empty seats in rooms bigger than the
// class, theory classes in laboratories, and one room carrying more than roomsPerDayBeforePenalty sessions on
// a day while others could share the load. Lower is better.
func roomPenalty(assignments []Assignment, offerings map[int64]domain.Offering, rooms map[int64]domain.Room) int {
	penalty := 0
	type roomDay struct {
		room int64
		day  int
	}
	load := map[roomDay]int{}
	for _, assignment := range assignments {
		penalty += wastedSeats(rooms[assignment.Slot.RoomID], offerings[assignment.OfferingID])
		load[roomDay{assignment.Slot.RoomID, assignment.Slot.Weekday}]++
	}
	if len(rooms) > 1 {
		for _, count := range load {
			if count > roomsPerDayBeforePenalty {
				penalty += count - roomsPerDayBeforePenalty
			}
		}
	}
	return penalty
}

func (p *problem) search(sessions []domain.Offering, slots []domain.Slot, result *[]Assignment) bool {
	p.steps++
	if p.steps%checkEvery == 0 && p.ctx != nil {
		if err := p.ctx.Err(); err != nil {
			p.stopped = err
		}
	}
	if p.stopped != nil {
		return false
	}
	index := len(*result)
	if index == len(sessions) {
		return true
	}
	offering := sessions[index]
	for _, candidate := range slots {
		if !p.allowed(candidate, offering, *result) {
			continue
		}
		*result = append(*result, Assignment{OfferingID: offering.ID, Slot: candidate})
		if p.search(sessions, slots, result) {
			return true
		}
		*result = (*result)[:len(*result)-1]
	}
	return false
}

func score(assignments []Assignment) int {
	if len(assignments) < 2 {
		return 0
	}
	byDay := map[int]int{}
	for _, assignment := range assignments {
		byDay[assignment.Slot.Weekday]++
	}
	penalty := 0
	for _, count := range byDay {
		if count > 3 {
			penalty += count - 3
		}
	}
	return penalty
}

// scoreWithPreferences returns a lower-is-better penalty. It keeps the hard
// constraint solver deterministic while making soft preferences measurable.
func scoreWithPreferences(assignments []Assignment, offerings map[int64]domain.Offering, preferences []domain.Preference) int {
	penalty := score(assignments)
	byFacultyDay := map[string]map[int][]Assignment{}
	for _, assignment := range assignments {
		faculty := offerings[assignment.OfferingID].FacultyID
		if byFacultyDay[faculty] == nil {
			byFacultyDay[faculty] = map[int][]Assignment{}
		}
		byFacultyDay[faculty][assignment.Slot.Weekday] = append(byFacultyDay[faculty][assignment.Slot.Weekday], assignment)
	}
	for _, preference := range preferences {
		weight := preference.Weight
		if weight <= 0 {
			weight = 1
		}
		for _, days := range byFacultyDay[preference.FacultyID] {
			for _, assignment := range days {
				if len(preference.PreferredWeekdays) > 0 && !containsInt(preference.PreferredWeekdays, assignment.Slot.Weekday) {
					penalty += weight
				}
				if preference.PreferredEnd > preference.PreferredStart && (assignment.Slot.Start < preference.PreferredStart || assignment.Slot.End > preference.PreferredEnd) {
					penalty += weight
				}
			}
		}
	}
	for _, days := range byFacultyDay {
		for _, items := range days {
			for i := range items {
				for j := i + 1; j < len(items); j++ {
					if items[i].Slot.End == items[j].Slot.Start || items[j].Slot.End == items[i].Slot.Start {
						penalty++
					}
				}
			}
		}
	}
	return penalty
}

func containsInt(values []int, wanted int) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func CandidateSlots(days, periods, rooms int) []domain.Slot {
	if days < 1 || periods < 1 || rooms < 1 {
		return nil
	}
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

func SameFacultyConflict(a, b domain.Offering) bool {
	return a.FacultyID != "" && a.FacultyID == b.FacultyID
}
func SameSectionConflict(a, b domain.Offering) bool {
	return a.SectionID != 0 && a.SectionID == b.SectionID
}

func Compatible(a, b domain.Offering) bool {
	return !SameFacultyConflict(a, b) && !SameSectionConflict(a, b)
}

func FilterCompatible(source domain.Offering, candidates []domain.Offering) []domain.Offering {
	result := make([]domain.Offering, 0, len(candidates))
	for _, candidate := range candidates {
		if Compatible(source, candidate) {
			result = append(result, candidate)
		}
	}
	return result
}

func NormalizeSlots(slots []domain.Slot) []domain.Slot {
	result := append([]domain.Slot(nil), slots...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Weekday != result[j].Weekday {
			return result[i].Weekday < result[j].Weekday
		}
		if result[i].Start != result[j].Start {
			return result[i].Start < result[j].Start
		}
		return result[i].RoomID < result[j].RoomID
	})
	return result
}

func IsRoomCapacitySufficient(capacity, students int) bool {
	return capacity > 0 && students > 0 && capacity >= students
}
func IsLaboratoryCompatible(required, laboratory bool) bool { return !required || laboratory }
func IsWeekdayValid(day int) bool                           { return day >= 1 && day <= 7 }
func IsTimeRangeValid(start, end int) bool                  { return start >= 0 && end > start }

func ValidateSlot(slot domain.Slot) error {
	if !IsWeekdayValid(slot.Weekday) {
		return errors.New("weekday is outside the academic week")
	}
	if !IsTimeRangeValid(slot.Start, slot.End) {
		return errors.New("slot has an invalid time range")
	}
	if slot.RoomID <= 0 {
		return errors.New("slot requires a room")
	}
	return nil
}

func ValidateRequest(request Request) error {
	if len(request.Offerings) == 0 {
		return errors.New("at least one offering is required")
	}
	if len(request.Slots) == 0 {
		return errors.New("at least one slot is required")
	}
	for _, slot := range request.Slots {
		if err := ValidateSlot(slot); err != nil {
			return err
		}
	}
	for _, offering := range request.Offerings {
		if offering.ID <= 0 || offering.RequiredSlots <= 0 {
			return errors.New("offering has invalid identity or requirements")
		}
	}
	return CheckLimits(request)
}

// CheckLimits refuses a request that gives a faculty member more weekly
// sessions than their limit.
func CheckLimits(request Request) error {
	if len(request.Limits) == 0 {
		return nil
	}
	limits := map[string]int{}
	for _, limit := range request.Limits {
		if limit.FacultyID == "" || limit.MaxSessions <= 0 {
			return errors.New("a workload limit needs a faculty member and a positive maximum")
		}
		limits[limit.FacultyID] = limit.MaxSessions
	}
	load := map[string]int{}
	var faculty []string
	for _, offering := range request.Offerings {
		if _, seen := load[offering.FacultyID]; !seen {
			faculty = append(faculty, offering.FacultyID)
		}
		load[offering.FacultyID] += offering.RequiredSlots
	}
	for _, id := range faculty {
		if limit, ok := limits[id]; ok && load[id] > limit {
			return fmt.Errorf("faculty %s needs %d sessions a week, more than their limit of %d", id, load[id], limit)
		}
	}
	return nil
}

func GenerateValidated(request Request) (Result, error) {
	return GenerateValidatedContext(context.Background(), request)
}

func GenerateValidatedContext(ctx context.Context, request Request) (Result, error) {
	if err := ValidateRequest(request); err != nil {
		return Result{}, err
	}
	return GenerateContext(ctx, request)
}

func RoomConflict(a, b domain.Slot) bool { return a.RoomID == b.RoomID && domain.Overlaps(a, b) }
func AnyRoomConflict(candidate domain.Slot, occupied []domain.Slot) bool {
	for _, slot := range occupied {
		if RoomConflict(candidate, slot) {
			return true
		}
	}
	return false
}

func FacultyConflict(candidate domain.Slot, faculty string, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	for _, assignment := range assignments {
		if domain.Overlaps(candidate, assignment.Slot) && offerings[assignment.OfferingID].FacultyID == faculty {
			return true
		}
	}
	return false
}

func SectionConflict(candidate domain.Slot, section int64, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	for _, assignment := range assignments {
		if domain.Overlaps(candidate, assignment.Slot) && offerings[assignment.OfferingID].SectionID == section {
			return true
		}
	}
	return false
}

// Feasible reports whether candidate is free of room, faculty and section clashes.
func Feasible(candidate domain.Slot, offering domain.Offering, assignments []Assignment, offerings map[int64]domain.Offering) bool {
	if AnyRoomConflict(candidate, slotsOf(assignments)) {
		return false
	}
	if FacultyConflict(candidate, offering.FacultyID, assignments, offerings) {
		return false
	}
	return !SectionConflict(candidate, offering.SectionID, assignments, offerings)
}

func slotsOf(assignments []Assignment) []domain.Slot {
	result := make([]domain.Slot, 0, len(assignments))
	for _, assignment := range assignments {
		result = append(result, assignment.Slot)
	}
	return result
}
