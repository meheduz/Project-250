package solver

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"time"

	"campusflow/services/scheduler/domain"
)

var ErrNoSolution = errors.New("no feasible timetable solution")

// ErrStopped wraps the context error when a search is cancelled or times out.
var ErrStopped = errors.New("timetable search stopped")

// checkEvery is how many search steps run between context checks.
const checkEvery = 1024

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
// the search proves no such timetable exists for the given slots, and
// ErrGaveUp when it stops looking without proving either way.
func Generate(request Request) (Result, error) {
	return GenerateContext(context.Background(), request)
}

// GenerateContext is Generate that stops with ErrStopped when ctx is done
// before any timetable is found. Once one is found, running out of time only
// ends the improvement phase: the best timetable so far is returned.
//
// The search works in two phases:
//
//  1. Find a timetable. Each weekly session is a variable whose domain is the
//     slots it may use. The search always picks the session with the fewest
//     slots left (dynamic minimum remaining values), tries its cheapest slots
//     first, and after every placement removes the slots that placement rules
//     out from every other session (forward checking). A session left with no
//     slot means the branch is dead, so the search backtracks at once. The
//     sessions of one offering take days in increasing order, which removes
//     the identical timetables that only swap those sessions.
//  2. Improve it. A local search moves one session at a time to any slot that
//     keeps every hard rule and lowers the penalty score, until no move helps
//     or the improvement budget is spent.
func GenerateContext(ctx context.Context, request Request) (Result, error) {
	if len(request.Offerings) == 0 {
		return Result{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	p := newProblem(request)
	p.ctx = ctx
	s, err := newSearch(&p, request)
	if err != nil {
		return Result{}, err
	}
	if !s.run() {
		switch {
		case p.stopped != nil:
			return Result{}, fmt.Errorf("%w: %w", ErrStopped, p.stopped)
		case s.gaveUp:
			return Result{}, ErrGaveUp
		default:
			return Result{}, ErrNoSolution
		}
	}
	assignments := s.assignments()
	assignments = p.improve(assignments, request.Preferences, s.slots)
	return Result{Assignments: assignments, Score: p.total(assignments, request.Preferences)}, nil
}

// ErrGaveUp means the search hit its node limit before finding a timetable
// or proving there is none. More slots or rooms, or fewer restrictions, help.
var ErrGaveUp = errors.New("timetable search gave up before finding a timetable")

// maxSearchNodes bounds phase 1. Forward checking makes most searches far
// smaller; the bound keeps a pathological request from running until the
// job timeout without saying why.
const maxSearchNodes = 2_000_000

// improveBudget bounds phase 2, so a large term still finishes promptly.
const improveBudget = 10 * time.Second

type variable struct {
	offering domain.Offering
	index    int // which of the offering's sessions, from 0
}

type removal struct {
	variable int
	domain   []int
}

type search struct {
	p        *problem
	slots    []domain.Slot
	vars     []variable
	domains  [][]int // slot indexes still allowed per variable
	assigned []int   // slot index per variable, -1 when unassigned
	current  []Assignment
	trail    []removal
	nodes    int // nodes in this attempt
	limit    int // node limit of this attempt
	spent    int // nodes in earlier attempts
	cutoff   bool
	gaveUp   bool
	rng      *rand.Rand
}

// firstRestart is the node limit of the first attempt; each restart doubles
// it. Restarts with shuffled tie-breaks stop one unlucky early choice from
// trapping the whole search, the usual cure for heavy-tailed backtracking.
const firstRestart = 2000

// run searches with restarts. An attempt that finishes without reaching its
// limit has explored everything, so its "no" is a proof of infeasibility.
func (s *search) run() bool {
	s.rng = rand.New(rand.NewSource(1))
	for s.limit = firstRestart; ; s.limit *= 2 {
		s.nodes, s.cutoff = 0, false
		if s.solve() {
			return true
		}
		if s.p.stopped != nil {
			return false
		}
		if !s.cutoff {
			return false
		}
		s.spent += s.nodes
		if s.spent >= maxSearchNodes {
			s.gaveUp = true
			return false
		}
	}
}

func newSearch(p *problem, request Request) (*search, error) {
	s := &search{p: p, slots: request.Slots}
	for _, offering := range request.Offerings {
		if offering.RequiredSlots <= 0 {
			return nil, ErrNoSolution
		}
		var options []int
		for i, candidate := range request.Slots {
			if p.fits(candidate, offering) {
				options = append(options, i)
			}
		}
		if distinctDays(request.Slots, options) < offering.RequiredSlots {
			return nil, ErrNoSolution
		}
		for k := 0; k < offering.RequiredSlots; k++ {
			s.vars = append(s.vars, variable{offering: offering, index: k})
			s.domains = append(s.domains, options)
			s.assigned = append(s.assigned, -1)
		}
	}
	return s, nil
}

func distinctDays(slots []domain.Slot, options []int) int {
	days := map[int]bool{}
	for _, i := range options {
		days[slots[i].Weekday] = true
	}
	return len(days)
}

// clash reports whether variable a in slot x rules out variable b in slot y.
func (s *search) clash(a int, x int, b int, y int) bool {
	va, vb := s.vars[a], s.vars[b]
	sx, sy := s.slots[x], s.slots[y]
	if va.offering.ID == vb.offering.ID {
		// Different days, in increasing order of the session index.
		if va.index < vb.index {
			return sy.Weekday <= sx.Weekday
		}
		return sy.Weekday >= sx.Weekday
	}
	if !domain.Overlaps(sx, sy) {
		return false
	}
	return sx.RoomID == sy.RoomID || SameFacultyConflict(va.offering, vb.offering) || SameSectionConflict(va.offering, vb.offering)
}

func (s *search) solve() bool {
	s.nodes++
	if s.nodes > s.limit {
		s.cutoff = true
		return false
	}
	if s.nodes%checkEvery == 0 {
		if err := s.p.ctx.Err(); err != nil {
			s.p.stopped = err
			return false
		}
	}
	next, ties := -1, 0
	for v := range s.vars {
		if s.assigned[v] >= 0 {
			continue
		}
		switch {
		case next < 0 || len(s.domains[v]) < len(s.domains[next]):
			next, ties = v, 1
		case len(s.domains[v]) == len(s.domains[next]) && s.spent > 0:
			// After the first attempt, break ties at random.
			ties++
			if s.rng.Intn(ties) == 0 {
				next = v
			}
		}
	}
	if next < 0 {
		return true
	}
	for _, x := range s.ordered(next) {
		mark := len(s.trail)
		if s.assign(next, x) && s.solve() {
			return true
		}
		s.unassign(next, mark)
		if s.p.stopped != nil || s.cutoff {
			return false
		}
	}
	return false
}

// ordered returns the variable's remaining slots, cheapest first; ties keep
// the request's slot order so results are deterministic.
func (s *search) ordered(v int) []int {
	type option struct{ slot, cost, tie int }
	options := make([]option, 0, len(s.domains[v]))
	for _, x := range s.domains[v] {
		tie := 0
		if s.spent > 0 {
			tie = s.rng.Int()
		}
		options = append(options, option{x, s.p.estimate(s.slots[x], s.vars[v].offering, s.current), tie})
	}
	sort.SliceStable(options, func(i, j int) bool {
		if options[i].cost != options[j].cost {
			return options[i].cost < options[j].cost
		}
		return options[i].tie < options[j].tie
	})
	result := make([]int, len(options))
	for i, o := range options {
		result[i] = o.slot
	}
	return result
}

// assign places v in slot x and prunes every other unassigned domain. It
// reports false when some domain is left empty.
func (s *search) assign(v, x int) bool {
	s.assigned[v] = x
	s.current = append(s.current, Assignment{OfferingID: s.vars[v].offering.ID, Slot: s.slots[x]})
	for u := range s.vars {
		if s.assigned[u] >= 0 {
			continue
		}
		var kept []int
		changed := false
		for i, y := range s.domains[u] {
			if s.clash(v, x, u, y) {
				if !changed {
					kept = append(make([]int, 0, len(s.domains[u])), s.domains[u][:i]...)
					changed = true
				}
				continue
			}
			if changed {
				kept = append(kept, y)
			}
		}
		if changed {
			s.trail = append(s.trail, removal{u, s.domains[u]})
			s.domains[u] = kept
			if len(kept) == 0 {
				return false
			}
		}
	}
	return true
}

func (s *search) unassign(v, mark int) {
	for len(s.trail) > mark {
		last := s.trail[len(s.trail)-1]
		s.domains[last.variable] = last.domain
		s.trail = s.trail[:len(s.trail)-1]
	}
	s.assigned[v] = -1
	s.current = s.current[:len(s.current)-1]
}

func (s *search) assignments() []Assignment {
	result := make([]Assignment, len(s.vars))
	for v, x := range s.assigned {
		result[v] = Assignment{OfferingID: s.vars[v].offering.ID, Slot: s.slots[x]}
	}
	return result
}

func (p *problem) total(assignments []Assignment, preferences []domain.Preference) int {
	return scoreWithPreferences(assignments, p.offerings, preferences) + roomPenalty(assignments, p.offerings, p.rooms)
}

// improve moves single sessions to better slots while every hard rule still
// holds, until no move lowers the score or the budget runs out.
func (p *problem) improve(assignments []Assignment, preferences []domain.Preference, slots []domain.Slot) []Assignment {
	deadline := time.Now().Add(improveBudget)
	best := p.total(assignments, preferences)
	others := make([]Assignment, 0, len(assignments))
	for improved := true; improved; {
		improved = false
		for i := range assignments {
			if p.ctx.Err() != nil || time.Now().After(deadline) {
				return assignments
			}
			offering := p.offerings[assignments[i].OfferingID]
			others = append(others[:0], assignments[:i]...)
			others = append(others, assignments[i+1:]...)
			original := assignments[i].Slot
			for _, candidate := range slots {
				if candidate == original || !p.allowed(candidate, offering, others) {
					continue
				}
				assignments[i].Slot = candidate
				if score := p.total(assignments, preferences); score < best {
					best, original, improved = score, candidate, true
				}
			}
			assignments[i].Slot = original
		}
	}
	return assignments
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
			penalty += teachingDayPenalty(items)
		}
	}
	return penalty
}

// maxConsecutive is how many back-to-back classes a teacher may have before
// each further one costs a point.
const maxConsecutive = 2

// teachingDayPenalty scores one teacher's day: a point for each idle gap
// between two classes, and a point for each class that extends a run of
// back-to-back classes beyond maxConsecutive.
func teachingDayPenalty(items []Assignment) int {
	if len(items) < 2 {
		return 0
	}
	sorted := append([]Assignment(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Slot.Start < sorted[j].Slot.Start })
	penalty, run := 0, 1
	for i := 1; i < len(sorted); i++ {
		switch {
		case sorted[i].Slot.Start == sorted[i-1].Slot.End:
			run++
			if run > maxConsecutive {
				penalty++
			}
		case sorted[i].Slot.Start > sorted[i-1].Slot.End:
			penalty++ // idle time between two classes
			run = 1
		default:
			run = 1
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
